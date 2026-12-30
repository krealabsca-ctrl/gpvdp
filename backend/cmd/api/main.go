// Comando api: servidor HTTP del ERP GPVDP.
// Aplica migraciones al arrancar y (opcional) siembra datos base.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
	"go.uber.org/zap"

	"github.com/gpvdp/erp/internal/auth"
	"github.com/gpvdp/erp/internal/bancos"
	"github.com/gpvdp/erp/internal/config"
	"github.com/gpvdp/erp/internal/conta"
	"github.com/gpvdp/erp/internal/correo"
	"github.com/gpvdp/erp/internal/cxc"
	"github.com/gpvdp/erp/internal/cxp"
	"github.com/gpvdp/erp/internal/database"
	"github.com/gpvdp/erp/internal/flujocaja"
	"github.com/gpvdp/erp/internal/grupo"
	"github.com/gpvdp/erp/internal/inventario"
	"github.com/gpvdp/erp/internal/logging"
	"github.com/gpvdp/erp/internal/nomina"
	"github.com/gpvdp/erp/internal/plantillas"
	"github.com/gpvdp/erp/internal/precios"
	"github.com/gpvdp/erp/internal/ratios"
	"github.com/gpvdp/erp/internal/rbac"
	"github.com/gpvdp/erp/internal/seed"
	"github.com/gpvdp/erp/internal/server"
	"github.com/gpvdp/erp/internal/shared"
	"github.com/gpvdp/erp/internal/sistema"
	"github.com/gpvdp/erp/migrations"
)

func main() {
	migrateOnly := flag.Bool("migrate-only", false, "aplica migraciones y termina")
	flag.Parse()
	if err := run(*migrateOnly); err != nil {
		fmt.Fprintln(os.Stderr, "error fatal:", err)
		os.Exit(1)
	}
}

func run(migrateOnly bool) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	logger, err := logging.New(cfg.Env)
	if err != nil {
		return err
	}
	defer func() { _ = logger.Sync() }()

	// Contexto raíz cancelable por señal: apaga el scheduler BCCR (y cualquier
	// trabajo en curso) ANTES de cerrar el pool en el shutdown graceful.
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := connectWithRetry(ctx, cfg.DatabaseURL, logger)
	if err != nil {
		return err
	}
	defer pool.Close()

	logger.Info("aplicando migraciones")
	if err := database.RunMigrations(migrations.FS, cfg.DatabaseURL); err != nil {
		return err
	}
	if migrateOnly {
		logger.Info("migraciones aplicadas (migrate-only); saliendo")
		return nil
	}

	if cfg.SeedOnStart {
		if err := seed.Run(ctx, pool, logger, cfg); err != nil {
			logger.Error("seed inicial falló (se continúa)", zap.Error(err))
		}
	}

	repo := auth.NewRepository(pool)
	svc := auth.NewService(repo, cfg.JWTSecret, cfg.AccessTTL, cfg.RefreshTTL)
	audit := shared.NewAudit(pool, logger)
	authH := auth.NewHandler(svc, audit, logger)

	// RBAC (matriz permiso × rol × empresa): siembra catálogo + matriz por defecto
	// (idempotente, en cada arranque) y provee el checker para el router.
	rbacSvc := rbac.NewService(rbac.NewRepository(pool), audit)
	if err := rbacSvc.EnsureDefaults(ctx); err != nil {
		logger.Error("rbac: no se pudieron sembrar los permisos por defecto (se continúa)", zap.Error(err))
	}
	rbacH := rbac.NewHandler(rbacSvc, logger)

	bancosSvc := bancos.NewService(bancos.NewRepository(pool), audit, logger, cfg.CierreBloqueante)
	// Sync BCCR (Fase D): inyecta el fetcher solo si hay credenciales; sin ellas el
	// motor de TC sigue 100% manual. El scheduler corre los días 1/15/último (§22).
	if fetcher := bancos.NewBCCRClient(cfg.BCCRWSURL, cfg.BCCREmail, cfg.BCCRToken, cfg.BCCRIndicador, cfg.BCCRTimeout); fetcher != nil {
		bancosSvc.SetBCCR(fetcher)
		if cfg.BCCRSyncEnabled {
			go correrSchedulerBCCR(ctx, bancosSvc, logger)
			logger.Info("scheduler BCCR activo (días 1/15/último)")
		} else {
			logger.Info("BCCR configurado pero scheduler desactivado (BCCR_SYNC_ENABLED=false); sync manual disponible")
		}
	} else {
		logger.Info("BCCR sin credenciales; tipo de cambio 100% manual")
	}
	bancosH := bancos.NewHandler(bancosSvc, logger)

	// ── Correo saliente POR EMPRESA (mig 0084) ──────────────────────────────────────────
	//
	// Antes el mailer se armaba UNA vez acá con las cuatro SMTP_* del proceso, así que las tres
	// empresas le escribían a sus proveedores desde el mismo buzón. Ahora acá solo se arma el
	// RESOLVER: el servidor y las credenciales se leen en cada envío, de la fila de esa empresa.
	//
	// El cifrador puede quedar en nil y el servidor ARRANCA IGUAL. Es deliberado: hay instalaciones
	// corriendo sin CIFRADO_SECRET —el instalador conserva los .env que ya existen— y hacer fatal la
	// variable convertiría una mejora del correo en la caída del ERP entero. El fallo se cobra donde
	// se puede leer y arreglar: 422 nombrando la variable al guardar una contraseña, y 422 también
	// al enviar por una empresa que ya tiene una guardada. Nunca se guarda en claro y nunca se cae
	// en silencio al correo global.
	cifrador, err := shared.NewCifrador(cfg.CifradoSecret)
	if err != nil {
		cifrador = nil
		logger.Warn("correo por empresa deshabilitado: no se pudo construir el cifrador; "+
			"el correo sigue saliendo por el SMTP global y guardar la contraseña de una empresa va a responder 422",
			zap.Error(err))
	}
	smtpGlobal := shared.SMTP{
		Host: hostDe(cfg.SMTPAddr), Puerto: puertoDe(cfg.SMTPAddr),
		Seguridad: shared.SeguridadSTARTTLS, Usuario: cfg.SMTPUser,
		Password: shared.Secreto(cfg.SMTPPass), Remitente: cfg.SMTPFrom,
	}
	if cfg.SMTPUser == "" {
		// Sin credenciales es MailHog: exigirle STARTTLS lo haría fallar siempre.
		smtpGlobal.Seguridad = shared.SeguridadNinguno
	}
	correoSvc := correo.NewService(correo.NewRepository(pool), audit, logger, cifrador, smtpGlobal, cfg.IsProduction())
	correoH := correo.NewHandler(correoSvc, logger)

	cxpSvc := cxp.NewService(cxp.NewRepository(pool), audit, logger)
	cxpSvc.SetMailer(cxp.NewMailer(correoSvc, smtpGlobal, logger))
	cxpSvc.SetPermisos(rbacSvc) // scoping por área: sin cxp.ver_todo, el validador solo ve su departamento
	// Siembra el set base de departamentos por empresa (idempotente, cada arranque).
	if err := cxpSvc.EnsureDepartamentos(ctx); err != nil {
		logger.Error("cxp: no se pudieron sembrar los departamentos base (se continúa)", zap.Error(err))
	}
	cxpH := cxp.NewHandler(cxpSvc, logger)
	// Huella Bancos↔CxP: Bancos es dueño del movimiento y CxP de la huella. Con este puerto,
	// al importar el estado de cuenta los pagos hechos por la macro se emparejan solos con su
	// factura (adaptador porque cada módulo tiene su propio tipo de resultado).
	bancosSvc.SetConciliadorCxP(conciliadorCxP{cxpSvc})

	// Plantillas de las notificaciones: el TEXTO de los correos es configuración por empresa.
	// CxP y RRHH le piden a este servicio el asunto y el cuerpo antes de enviar.
	plantillasSvc := plantillas.NewService(plantillas.NewRepository(pool), audit)
	plantillasH := plantillas.NewHandler(plantillasSvc, logger)
	cxpSvc.SetPlantillas(plantillasSvc)

	// Los recordatorios de las responsabilidades (migración 0144). Va DESPUÉS de SetPlantillas
	// a propósito: arrancarlo antes dejaría una ventana en la que los correos saldrían con el
	// texto de fábrica en vez del que la empresa escribió.
	//
	// No se enciende acá: el proceso le pregunta a la base qué empresas lo tienen activado, y el
	// parámetro nace apagado. Si nadie lo encendió, este bucle no manda un solo correo.
	go correrSchedulerResponsabilidades(ctx, cxpSvc, logger)

	// RRHH / Nómina (Fase 3): siembra el catálogo base de conceptos (idempotente).
	// Los de sistema nacen con banderas bloqueadas: comisiones/bonos habituales SON salario.
	nominaSvc := nomina.NewService(nomina.NewRepository(pool), audit, logger)
	if err := nominaSvc.EnsureConceptos(ctx); err != nil {
		logger.Error("nomina: no se pudieron sembrar los conceptos base (se continúa)", zap.Error(err))
	}
	// RRHH notifica boletas y vacaciones por correo (antes no enviaba nada).
	// Nómina manda por el MISMO resolver que CxP: la boleta de un empleado de Coopeprofa sale del
	// buzón de Coopeprofa. Antes salía del correo global —en la práctica, el de Valle de Paz—.
	nominaSvc.SetNotificaciones(plantillasSvc, nomina.NewMailer(correoSvc, smtpGlobal))
	// ── Cuentas por cobrar. El scoping por sede se resuelve con la misma matriz RBAC.
	cxcSvc := cxc.NewService(cxc.NewRepository(pool), audit, logger)
	cxcSvc.SetPermisos(rbacSvc)
	cxcH := cxc.NewHandler(cxcSvc, logger)
	inventarioSvc := inventario.NewService(inventario.NewRepository(pool), audit, logger)
	// Consignación: al usar un cofre del proveedor nace una cuenta por pagar. Inventario declara el
	// puerto y acá se satisface con CxP, igual que Bancos con la conciliación por huella. Si esta
	// línea no estuviera, el módulo seguiría funcionando y solo quedaría inhabilitado el botón de
	// facturar —la cola de «qué se le debe al proveedor» vale por sí sola—.
	inventarioSvc.SetFacturadorCxP(facturadorCxP{svc: cxpSvc})
	inventarioH := inventario.NewHandler(inventarioSvc, logger)

	nominaH := nomina.NewHandler(nominaSvc, logger)

	// Calculadora de precios: ancla el precio de venta al costo real de CxP.
	preciosSvc := precios.NewService(precios.NewRepository(pool))
	// Las comisiones habituales SON salario en CR, así que su costo real lleva las cargas
	// patronales. El factor se pide a nómina, que ya las tiene versionadas por año.
	preciosSvc.SetCargasSociales(cargasDeNomina{svc: nominaSvc})
	preciosH := precios.NewHandler(preciosSvc, logger)

	// ── Vista consolidada del grupo ──
	// Solo lee, y es la única que cruza empresas. No recibe ningún otro servicio: resuelve el alcance
	// desde las membresías del usuario, así que no otorga acceso nuevo ni depende de ningún módulo.
	grupoH := grupo.NewHandler(grupo.NewService(grupo.NewRepository(pool), logger), logger)

	// ── Los errores del sistema (mig 0107) ──
	// Es a la vez el que ESCRIBE —desde el middleware, en cada 5xx y cada panic— y el que los
	// sirve para consulta. Un solo servicio para los dos lados: si el que guarda y el que lee se
	// separaran, nada garantizaría que lo que se muestra sea lo que se guardó.
	sistemaSvc := sistema.NewService(sistema.NewRepository(pool), logger)
	// El aviso por correo de las caídas (2-dic-2026). Apagado mientras no haya dirección: una
	// instalación nueva no tiene a quién avisarle, y un valor de fábrica mandaría los avisos de
	// todas a un buzón que no es de su dueño.
	//
	// Sale por el SMTP GLOBAL y no por el correo saliente de una empresa: el incidente que más
	// importa —un 500 en el login— no tiene empresa, así que no hay buzón de empresa que usar.
	switch {
	case cfg.IncidentesAvisoA == "":
		logger.Info("aviso de incidentes apagado: falta INCIDENTES_AVISO_A")
	case !shared.EmailValido(cfg.IncidentesAvisoA):
		logger.Warn("aviso de incidentes apagado: INCIDENTES_AVISO_A no es un correo válido",
			zap.String("valor", cfg.IncidentesAvisoA))
	case !smtpGlobal.Configurado():
		logger.Warn("aviso de incidentes apagado: el SMTP global no está configurado (SMTP_ADDR/SMTP_FROM)")
	default:
		para := cfg.IncidentesAvisoA
		sistemaSvc.SetAviso(sistema.NewAviso(para, func(asunto, cuerpo string) error {
			// Contexto propio y acotado: este envío NO cuelga del contexto de la petición que
			// falló, que para cuando el correo sale ya está cancelado.
			ctxAviso, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			return shared.Enviar(ctxAviso, smtpGlobal, shared.Sobre{Para: para, Asunto: asunto, Cuerpo: cuerpo})
		}, logger))
		logger.Info("aviso de incidentes encendido", zap.String("para", para))
	}
	sistemaH := sistema.NewHandler(sistemaSvc, logger)
	// Las consultas lentas del motor (mig 0120): lee `pg_stat_statements` para que «el sistema
	// está lento» deje de ser una conjetura.
	rendimientoH := sistema.NewHandlerRendimiento(
		sistema.NewServiceRendimiento(sistema.NewRepositoryRendimiento(pool)), logger)

	// ── Contabilidad · Fase 1: el plan de cuentas (mig 0109) ──
	// No recibe ningún otro servicio a propósito: la contabilidad LEE lo que los demás módulos
	// producen, y en esta fase todavía no lee nada. Bancos, CxP, CxC y nómina no la conocen.
	contaH := conta.NewHandler(conta.NewService(conta.NewRepository(pool), audit, logger), logger)

	// ── Flujo de caja a 13 semanas (mig 0114) ──
	// Como `grupo`, es una VISTA: cruza bancos, CxP, CxC y nómina, y solo lee —salvo la política
	// de caja, que es su propia decisión y su propia tabla—. Vive aparte para que se vea que
	// cruza módulos y nadie meta por accidente una consulta así dentro de bancos.
	flujoCajaH := flujocaja.NewHandler(
		flujocaja.NewService(flujocaja.NewRepository(pool), audit, logger), logger)

	// ── Ratios del ciclo de efectivo (mig 0115) ──
	// Otra VISTA: cruza CxC y CxP y solo lee. DSO, DPO y el ciclo —lo primero que pregunta un
	// banco o un due diligence, y lo que el sistema no tenía teniendo los datos adentro.
	ratiosH := ratios.NewHandler(ratios.NewService(ratios.NewRepository(pool), logger), logger)

	router := server.NewRouter(cfg, logger, authH, bancosH, cxpH, cxcH, nominaH, rbacH, plantillasH, correoH, inventarioH, grupoH, preciosH, sistemaH, rendimientoH, contaH, flujoCajaH, ratiosH, rbacSvc, estadoDelSistema{pool}, registroDeIncidentes{sistemaSvc})

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		logger.Info("servidor escuchando", zap.String("addr", srv.Addr))
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Fatal("error al escuchar", zap.Error(err))
		}
	}()

	<-ctx.Done()
	stop() // restaura el comportamiento por defecto de la señal (2.º Ctrl-C mata)

	logger.Info("apagando servidor…")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("apagado: %w", err)
	}
	return nil
}

// correrSchedulerResponsabilidades abre el mes solo (migración 0145) y manda los avisos (0144).
//
// Despierta cada 6 horas y NO lleva cuenta de lo que mandó: la cuenta la lleva la base, con un
// UNIQUE por (empresa, clase, persona, día). Por eso cuatro despertares producen un correo, y por
// eso reiniciar el servidor cinco veces en una mañana tampoco duplica nada.
//
// SOLO ESCRIBE EN HORARIO DE OFICINA (7 a 19, hora de Costa Rica). Un ticker de 6 horas que
// arranca de madrugada le mandaría a la gente un recordatorio de trabajo a las 3 a.m.; el aviso
// espera al siguiente ciclo y sale a una hora en la que alguien puede hacer algo con él.
//
// Nunca tumba el servidor: todo fallo se registra y se reintenta en el próximo ciclo.
func correrSchedulerResponsabilidades(ctx context.Context, svc *cxp.Service, logger *zap.Logger) {
	tick := time.NewTicker(6 * time.Hour)
	defer tick.Stop()
	revisar := func() {
		ahora := time.Now()

		// PRIMERO se abre el mes, y SIN la restricción de horario. Son dos cosas distintas:
		// abrir el mes no le escribe a nadie —crea las filas que alguien tendría que crear
		// igual— y si el servidor arranca a las 3 de la mañana del día 1, mejor que la lista
		// exista desde esa hora. Además tiene que correr ANTES que los avisos: un mes sin abrir
		// no tiene de qué avisar.
		if empresas, err := svc.EmpresasConApertura(ctx); err != nil {
			logger.Warn("apertura automática: no se pudo saber qué empresas la tienen encendida", zap.Error(err))
		} else {
			for _, empresaID := range empresas {
				res, err := svc.AbrirElMesSolo(ctx, empresaID, ahora)
				if err != nil {
					logger.Warn("apertura automática: falló", zap.String("empresa", empresaID), zap.Error(err))
					continue
				}
				if res.Creadas > 0 {
					logger.Info("el mes se abrió solo", zap.String("empresa", empresaID),
						zap.String("periodo", res.Periodo), zap.Int("filas", res.Creadas))
				}
			}
		}

		// Los avisos sí esperan al horario de oficina: un recordatorio de trabajo a las 3 a.m.
		// no lo puede atender nadie.
		if h := ahora.In(cxp.ZonaCR).Hour(); h < 7 || h >= 19 {
			return
		}
		empresas, err := svc.EmpresasConRecordatorios(ctx)
		if err != nil {
			logger.Warn("recordatorios: no se pudo saber qué empresas los tienen encendidos", zap.Error(err))
			return
		}
		for _, empresaID := range empresas {
			res, err := svc.CorrerRecordatorios(ctx, empresaID, ahora)
			if err != nil {
				logger.Warn("recordatorios: falló la corrida", zap.String("empresa", empresaID), zap.Error(err))
				continue
			}
			if res.Enviados > 0 || res.Fallidos > 0 || len(res.SinCorreo) > 0 {
				logger.Info("recordatorios enviados",
					zap.String("empresa", empresaID), zap.String("dia", res.Dia),
					zap.Int("enviados", res.Enviados), zap.Int("fallidos", res.Fallidos),
					zap.Int("sin_correo", len(res.SinCorreo)), zap.Bool("resumen_semanal", res.Resumen))
			}
		}
	}
	revisar() // al arrancar, por si hoy toca y el proceso estuvo caído
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			revisar()
		}
	}
}

// correrSchedulerBCCR dispara el sync del BCCR una vez al día en días 1/15/último.
// Chequea cada 6h (barato). El día solo se marca como hecho si TODAS las empresas
// sincronizaron: ante fallo (BCCR caído, red), el siguiente tick REINTENTA — es
// idempotente porque el upsert BCCR jamás pisa un override MANUAL. Nunca tumba el servidor.
func correrSchedulerBCCR(ctx context.Context, svc *bancos.Service, logger *zap.Logger) {
	var ultimoDiaOK string
	tick := time.NewTicker(6 * time.Hour)
	defer tick.Stop()
	revisar := func() {
		ahora := time.Now()
		hoy := ahora.Format("2006-01-02")
		if hoy == ultimoDiaOK || !bancos.EsDiaDeSync(ahora) {
			return
		}
		logger.Info("sync BCCR programado", zap.String("fecha", hoy))
		if svc.SyncProgramado(ctx, hoy) {
			ultimoDiaOK = hoy
		} else {
			logger.Warn("sync BCCR incompleto; se reintentará en el próximo ciclo", zap.String("fecha", hoy))
		}
	}
	revisar() // al arrancar, por si hoy es día de captura
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			revisar()
		}
	}
}

// hostDe / puertoDe parten el `SMTP_ADDR` ("host:puerto") del correo global, que es la caída para
// las empresas que todavía no configuraron el suyo. Un valor vacío o mal formado deja el host
// vacío, y entonces `shared.SMTP.Configurado()` da false y el envío responde «falta configurar el
// correo» en vez de intentar contra la nada.
func hostDe(addr string) string {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return ""
	}
	return host
}

func puertoDe(addr string) int {
	_, puerto, err := net.SplitHostPort(addr)
	if err != nil {
		return 0
	}
	n, err := strconv.Atoi(puerto)
	if err != nil {
		return 0
	}
	return n
}

// connectWithRetry espera a que PostgreSQL esté listo (útil con docker compose).
func connectWithRetry(ctx context.Context, url string, logger *zap.Logger) (*pgxpool.Pool, error) {
	var lastErr error
	for i := 0; i < 30; i++ {
		pool, err := database.NewPool(ctx, url)
		if err == nil {
			return pool, nil
		}
		lastErr = err
		logger.Warn("esperando a la base de datos…", zap.Int("intento", i+1))
		time.Sleep(2 * time.Second)
	}
	return nil, fmt.Errorf("no se pudo conectar a la base de datos: %w", lastErr)
}

// facturadorCxP adapta el servicio de CxP al puerto que espera Inventario para la consignación.
//
// La provisión nace como documento de tipo INTERNO y no CXP, y es deliberado:
//
//   - INTERNO es «vía expresa» en CxP (no exige clave de Hacienda, no se enruta a un departamento y
//     no pasa por la validación de área). Una provisión que generó el sistema no tiene una factura
//     electrónica detrás todavía, y enrutarla a un departamento la trancaría: hay 14 departamentos
//     activos y solo 2 tienen validador asignado.
//   - Es el mismo camino que ya usa la reposición de caja chica con REINTEGRO.
//
// La clave sí va explícita aunque INTERNO no la exija: es la llave de idempotencia. CxP tiene un
// UNIQUE por (empresa, clave), así que un segundo intento de facturar la misma unidad choca contra
// el duplicado en vez de crear otra cuenta por pagar. Si se dejara vacía, CxP la generaría aleatoria
// y cada reintento fabricaría una factura nueva por el mismo cofre.
type facturadorCxP struct{ svc *cxp.Service }

func (f facturadorCxP) CrearProvisionConsignacion(ctx context.Context, empresaID string, fc inventario.FacturaConsignacion, usuarioID string) (string, string, error) {
	// El monto es el costo de la unidad TAL CUAL, sin IVA: decisión del Director Financiero. Se le
	// paga el número que la bodega tecleó al recibir el cofre; el IVA lo trae la factura real del
	// proveedor cuando llega y se concilia.
	total, err := decimal.NewFromString(fc.TotalCRC)
	if err != nil {
		return "", "", fmt.Errorf("provisión de consignación: monto %q inválido: %w", fc.TotalCRC, err)
	}
	doc, err := f.svc.CrearDocumento(ctx, empresaID, cxp.DocumentoInput{
		ProveedorID:  fc.ProveedorID,
		Clave:        fc.Clave,
		Consecutivo:  fc.Consecutivo,
		FechaEmision: fc.Fecha,
		Moneda:       "CRC",
		Total:        total,
		Descripcion:  fc.Descripcion,
		Tipo:         cxp.TipoInterno,
		// EL candado contra el doble pago. La provisión NO se paga: se reemplaza por la factura
		// electrónica real del proveedor cuando llega. Sin esta marca recorría el camino completo
		// hasta el archivo del banco —es vía expresa, se aprueba directo desde RECIBIDO— y si alguien
		// la pagaba antes de conciliarla, después entraba la factura verdadera y se pagaba el mismo
		// cofre dos veces.
		BloqueadoParaPago: true,
		BloqueoMotivo: "provisión de consignación: no se paga, se reemplaza por la factura del " +
			"proveedor desde Inventario › Consignación",
	}, usuarioID)
	if err != nil {
		return "", "", errorDeCxP(err)
	}
	return doc.ID, doc.Consecutivo, nil
}

func (f facturadorCxP) AnularProvision(ctx context.Context, empresaID, documentoID, motivo, usuarioID string) error {
	_, err := f.svc.AnularConMotivo(ctx, empresaID, documentoID, motivo, usuarioID)
	return errorDeCxP(err)
}

func (f facturadorCxP) DocumentoPorID(ctx context.Context, empresaID, documentoID string) (inventario.DocumentoCxP, error) {
	// DocumentoPorID de CxP ya filtra por empresa_id: un documento de otra empresa vuelve como «no
	// encontrado». Eso es lo que impide enlazar una unidad a la factura de otra empresa.
	d, err := f.svc.DocumentoPorID(ctx, empresaID, documentoID)
	if err != nil {
		return inventario.DocumentoCxP{}, errorDeDocumentoReal(err)
	}
	return inventario.DocumentoCxP{
		ID: d.ID, Consecutivo: d.Consecutivo, ProveedorID: d.ProveedorID,
		Estado: d.Estado, TotalCRC: d.TotalCRC,
	}, nil
}

func (f facturadorCxP) ProvisionPorClave(ctx context.Context, empresaID, clave string) (inventario.DocumentoCxP, error) {
	d, err := f.svc.DocumentoPorClave(ctx, empresaID, clave)
	if err != nil {
		return inventario.DocumentoCxP{}, errorDeDocumentoReal(err)
	}
	return inventario.DocumentoCxP{
		ID: d.ID, Consecutivo: d.Consecutivo, ProveedorID: d.ProveedorID,
		Estado: d.Estado, TotalCRC: d.TotalCRC,
	}, nil
}

// errorDeCxP traduce los rechazos de CxP al vocabulario de inventario.
//
// Es la razón de ser del adaptador. Sin esta traducción, un error del paquete cxp llega al switch de
// responder() de inventario, que no lo reconoce, y sale como 500 «error interno»: el usuario no puede
// distinguir «esa factura ya existe» —que es el guardarraíl de idempotencia funcionando— de un
// servidor caído, así que reintenta lo mismo. Es la quinta vez que este proyecto se topa con esta
// misma clase de defecto, y por eso la traducción vive acá y no en cada llamador.
func errorDeCxP(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, cxp.ErrDocumentoDuplicado):
		return inventario.ErrProvisionYaExisteEnCxP
	case errors.Is(err, cxp.ErrProveedorNoEncontrado):
		return fmt.Errorf("%w: el proveedor de la unidad no existe en cuentas por pagar", inventario.ErrCxPRechazo)
	case errors.Is(err, cxp.ErrDocumentoNoEncontrado):
		return inventario.ErrDocumentoRealNoEncontrado
	case errors.Is(err, cxp.ErrTransicionInvalida):
		return fmt.Errorf("%w: el estado de esa factura no permite anularla desde acá; revisala en cuentas por pagar", inventario.ErrCxPRechazo)
	default:
		// Cualquier otro rechazo viaja con su mensaje: es mejor mostrar el texto de CxP que esconderlo
		// detrás de «error interno».
		return fmt.Errorf("%w: %v", inventario.ErrCxPRechazo, err)
	}
}

// errorDeDocumentoReal traduce la búsqueda de un documento. «No encontrado» incluye el caso de que
// sea de otra empresa, porque la consulta de CxP filtra por empresa_id.
func errorDeDocumentoReal(err error) error {
	if errors.Is(err, cxp.ErrDocumentoNoEncontrado) {
		return inventario.ErrDocumentoRealNoEncontrado
	}
	return errorDeCxP(err)
}

// conciliadorCxP adapta el servicio de CxP al puerto que espera Bancos. Cada módulo declara su
// propio tipo de resultado para no depender del otro; acá se traduce en un solo lugar.
type conciliadorCxP struct{ svc *cxp.Service }

func (c conciliadorCxP) PrefijoHuella() string { return c.svc.PrefijoHuella() }

func (c conciliadorCxP) ConciliarHuella(ctx context.Context, empresaID, descripcion, montoBanco, monedaBanco, usuarioID string) (bancos.ResultadoHuella, error) {
	r, err := c.svc.ConciliarHuella(ctx, empresaID, descripcion, montoBanco, monedaBanco, usuarioID)
	if err != nil {
		return bancos.ResultadoHuella{}, err
	}
	return bancos.ResultadoHuella{
		Veredicto: r.Veredicto, Huella: r.Huella,
		DocumentoID: r.DocumentoID, Consecutivo: r.Consecutivo, Proveedor: r.Proveedor,
		ConceptoID: r.ConceptoID, ClasificacionID: r.ClasificacionID,
		MontoEsperado: r.MontoEsperado, MontoBanco: r.MontoBanco,
		// La moneda de la factura: sin ella un MONEDA_DIFERENTE diría que algo no calza sin decir
		// contra qué.
		MonedaEsperada: r.MonedaEsperada,
		// Un pago agrupado trae la remesa en vez del documento: Bancos enlaza contra una u otra.
		// Si esta línea se olvidara, el pago se conciliaría en CxP y el movimiento quedaría suelto.
		RemesaID: r.RemesaID, Facturas: r.Facturas,
	}, nil
}

// DesconciliarPago: deshacer el enlace, para cuando se emparejó el débito equivocado.
func (c conciliadorCxP) DesconciliarPago(ctx context.Context, empresaID, documentoID, remesaID, usuarioID, motivo string) (int, error) {
	return c.svc.Desconciliar(ctx, empresaID, documentoID, remesaID, usuarioID, motivo)
}

// ConciliarDocumento: el enlace que elige una persona desde el arqueo de excepción.
func (c conciliadorCxP) ConciliarDocumento(ctx context.Context, empresaID, documentoID, montoBanco, monedaBanco, usuarioID, motivo string) (bancos.ResultadoHuella, error) {
	r, err := c.svc.ConciliarPorDocumento(ctx, empresaID, documentoID, montoBanco, monedaBanco, usuarioID, motivo)
	if err != nil {
		// El resultado viaja AUNQUE haya error: cuando el rechazo es por monto o por moneda, trae
		// lo esperado y lo que trajo el banco, que es lo que la pantalla tiene que mostrar para que
		// la persona entienda por qué no se enlazó.
		return bancos.ResultadoHuella{
			Veredicto: r.Veredicto, Huella: r.Huella, DocumentoID: r.DocumentoID,
			Consecutivo: r.Consecutivo, Proveedor: r.Proveedor,
			MontoEsperado: r.MontoEsperado, MontoBanco: r.MontoBanco, MonedaEsperada: r.MonedaEsperada,
		}, err
	}
	return bancos.ResultadoHuella{
		Veredicto: r.Veredicto, Huella: r.Huella,
		DocumentoID: r.DocumentoID, Consecutivo: r.Consecutivo, Proveedor: r.Proveedor,
		ConceptoID: r.ConceptoID, ClasificacionID: r.ClasificacionID,
		MontoEsperado: r.MontoEsperado, MontoBanco: r.MontoBanco,
		MonedaEsperada: r.MonedaEsperada, RemesaID: r.RemesaID, Facturas: r.Facturas,
	}, nil
}

// cargasDeNomina satisface el puerto que declara `precios` para saber cuánto cuesta de verdad
// una comisión.
//
// Vive acá y no dentro de `precios` por la misma razón que el facturador de consignación vive
// acá y no dentro de Inventario: el módulo declara QUÉ necesita y el armado decide con qué se
// satisface. Si esta línea no estuviera, la calculadora seguiría funcionando y solo mostraría la
// comisión bruta diciendo que no pudo completar el costo patronal.
type cargasDeNomina struct{ svc *nomina.Service }

// PorcentajePatronal suma las cargas PATRONALES del año más el INS de riesgos del trabajo.
//
// El INA se excluye cuando la empresa no lo aplica, igual que en el cálculo de la planilla: si
// acá se sumara siempre, el costo de la comisión saldría 1,5 puntos más alto que el de la
// planilla por el mismo salario, y los dos números tienen que cuadrar.
func (c cargasDeNomina) PorcentajePatronal(ctx context.Context, empresaID string, anio int) (decimal.Decimal, error) {
	p, err := c.svc.Parametros(ctx, empresaID, anio)
	if err != nil {
		return decimal.Zero, err
	}
	total := decimal.Zero
	for _, carga := range p.Cargas {
		if carga.Tipo != nomina.CargaPatronal {
			continue
		}
		if carga.Codigo == "INA" && !p.AplicaINA {
			continue
		}
		pct, err := decimal.NewFromString(carga.Pct)
		if err != nil {
			return decimal.Zero, err
		}
		total = total.Add(pct)
	}
	ins, err := decimal.NewFromString(p.INSRiesgosPct)
	if err != nil {
		return decimal.Zero, err
	}
	return total.Add(ins), nil
}

// registroDeIncidentes satisface el puerto que declara `server` para guardar los errores.
//
// Es una traducción de tipos y nada más: `server` declara su propia forma del incidente para no
// importar `sistema`, igual que hace con EstadoDelSistema. El adaptador vive acá, donde los dos
// paquetes ya se conocen.
type registroDeIncidentes struct{ svc *sistema.Service }

func (r registroDeIncidentes) Registrar(ctx context.Context, in server.IncidenteRegistrado) {
	r.svc.Registrar(ctx, sistema.Incidente{
		Referencia: in.Referencia,
		EmpresaID:  in.EmpresaID,
		UsuarioID:  in.UsuarioID,
		Metodo:     in.Metodo,
		Ruta:       in.Ruta,
		Estado:     in.Estado,
		Operacion:  in.Operacion,
		Detalle:    in.Detalle,
		Panico:     in.Panico,
		Traza:      in.Traza,
	})
}

// estadoDelSistema satisface el puerto que declara `server` para `/readyz`.
//
// Vive acá y no dentro de `server` por la misma razón que los demás adaptadores: el router no
// tiene por qué conocer pgx, y así la verificación se puede cambiar —o doblar en una prueba— sin
// tocar el servidor.
type estadoDelSistema struct{ pool *pgxpool.Pool }

func (e estadoDelSistema) Ping(ctx context.Context) error { return e.pool.Ping(ctx) }

// Esquema lee la versión aplicada y la marca de migración a medias.
//
// Si la tabla no existe todavía, no es un error del chequeo: es una base sin migrar, y eso se
// informa como versión 0 y «sucia», porque servir con un esquema inexistente no es estar listo.
func (e estadoDelSistema) Esquema(ctx context.Context) (int64, bool, error) {
	var version int64
	var sucio bool
	err := e.pool.QueryRow(ctx, `SELECT version, dirty FROM schema_migrations`).Scan(&version, &sucio)
	if err != nil {
		return 0, true, nil
	}
	return version, sucio, nil
}

// HayEmpresas comprueba que la siembra inicial se haya completado.
//
// Sin empresas, entrar es imposible —el ingreso exige elegir una— y el sistema queda instalado y
// sin poder usarse. Pasó de verdad: la siembra fallaba en silencio desde la migración 0067 y el
// arranque seguía adelante. Ver internal/seed.
func (e estadoDelSistema) HayEmpresas(ctx context.Context) (bool, error) {
	var hay bool
	if err := e.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM empresa)`).Scan(&hay); err != nil {
		return false, err
	}
	return hay, nil
}
