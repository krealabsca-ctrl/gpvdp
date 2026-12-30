package cxc

// El reparto de la cartera: catálogo de gestores, asignación y «mi cartera».

import (
	"encoding/csv"
	"errors"
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/gpvdp/erp/internal/httpx"
)

// filtrosDeQuery arma el filtro de la cartera desde la URL.
//
// UNA SOLA FUNCIÓN, y no una copia por endpoint: el listado y la asignación en lote TIENEN que
// entender la misma URL. Si la asignación leyera un parámetro de menos, el supervisor vería 340
// contratos en pantalla y le cambiaría el dueño a 12.231.
func filtrosDeQuery(c *gin.Context) FiltrosContratos {
	return FiltrosContratos{
		Q:            c.Query("q"),
		SedeID:       c.Query("sede_id"),
		ModalidadID:  c.Query("modalidad_id"),
		FormaPagoID:  c.Query("forma_pago_id"),
		AsociacionID: c.Query("asociacion_id"),
		Estado:       c.Query("estado"),
		ConSaldo:     c.Query("con_saldo") == "true",
		SoloVencido:  c.Query("solo_vencido") == "true",
		EnRevision:   c.Query("en_revision") == "true",

		NoCuadraConOrigen: c.Query("no_cuadra_origen") == "true",
		TipoServicio:      c.Query("tipo_servicio"),
		TramoCodigo:       c.Query("tramo"),
		// Un año o un mes que no es número queda en 0, que es «sin filtro». Mejor que devolver
		// un error: un enlace viejo con basura en la URL enseña la cartera completa, no una
		// pantalla rota.
		ProximoPagoAnio: atoiDefault(c.Query("proximo_pago_anio"), 0),
		ProximoPagoMes:  atoiDefault(c.Query("proximo_pago_mes"), 0),
		GestorID:        c.Query("gestor_id"),
		SinGestor:       c.Query("sin_gestor") == "true",
		Orden:           c.Query("orden"),
		Page:            atoiDefault(c.Query("page"), 1),
		PageSize:        atoiDefault(c.Query("page_size"), 50),
	}
}

// Gestores GET /v1/cxc/gestores — quiénes cobran, con cuánta cartera tiene cada uno.
func (h *Handler) Gestores(c *gin.Context) {
	empresaID, _, usuarioID, ok := h.claims(c)
	if !ok {
		return
	}
	g, err := h.svc.Gestores(c.Request.Context(), empresaID, usuarioID, c.Query("desde"), c.Query("hasta"))
	if err != nil {
		h.error(c, err, "gestores")
		return
	}
	if g.Items == nil {
		g.Items = []Gestor{}
	}
	c.JSON(http.StatusOK, g)
}

type gestorRequest struct {
	ID        string `json:"id"`
	Nombre    string `json:"nombre"`
	UsuarioID string `json:"usuario_id"`
	Activo    *bool  `json:"activo"`
}

// GuardarGestor POST /v1/cxc/gestores (cxc.asignar_gestor) — crea, renombra, activa o vincula
// al gestor con un usuario del ERP. Ese vínculo es lo que le habilita «mi cartera».
func (h *Handler) GuardarGestor(c *gin.Context) {
	empresaID, _, _, ok := h.claims(c)
	if !ok {
		return
	}
	var in gestorRequest
	if err := c.ShouldBindJSON(&in); err != nil {
		httpx.Abort(c, http.StatusBadRequest, httpx.CodeValidacion, "el nombre del gestor es obligatorio")
		return
	}
	activo := true
	if in.Activo != nil {
		activo = *in.Activo
	}
	g, err := h.svc.GuardarGestor(c.Request.Context(), empresaID, in.ID, in.Nombre, in.UsuarioID, activo)
	if err != nil {
		h.error(c, err, "guardar-gestor")
		return
	}
	c.JSON(http.StatusOK, g)
}

type asignarRequest struct {
	GestorID  string   `json:"gestor_id"`
	Contratos []string `json:"contratos"`
	// PorFiltro: aplicar a TODO lo que calza con los parámetros de la URL. Se pide explícito
	// para que repartir miles de contratos nunca sea algo que pasó por descuido.
	PorFiltro bool `json:"por_filtro"`
}

// AsignarGestor POST /v1/cxc/contratos/asignar-gestor (cxc.asignar_gestor).
//
// Dos caminos: una lista de contratos marcados, o todo lo que calza con el filtro de la URL —el
// mismo que la pantalla acaba de mostrar con su conteo—. Devuelve cuántos cambiaron de dueño.
func (h *Handler) AsignarGestor(c *gin.Context) {
	empresaID, rol, usuarioID, ok := h.claims(c)
	if !ok {
		return
	}
	var in asignarRequest
	if err := c.ShouldBindJSON(&in); err != nil {
		httpx.Abort(c, http.StatusBadRequest, httpx.CodeValidacion, "falta decir a quién y sobre qué contratos")
		return
	}
	if len(in.Contratos) == 0 {
		// EL LOTE SE FUE A SU PROPIA PUERTA (0146). Esta ruta mueve contratos NOMBRADOS; pasarle
		// a alguien todo lo que un filtro muestra es otro permiso, `cxc.repartir_cartera`, y va
		// por POST /cxc/contratos/repartir. Un cliente viejo que mande `por_filtro` acá recibe
		// este mensaje en vez de repartir la cartera sin que nadie haya revisado el permiso.
		httpx.Abort(c, http.StatusBadRequest, httpx.CodeValidacion,
			"elija los contratos: repartir todo lo filtrado se pide en «Repartir cartera en lote»")
		return
	}
	p := AsignacionPedida{GestorID: in.GestorID, Contratos: in.Contratos}
	n, err := h.svc.AsignarGestor(c.Request.Context(), empresaID, rol, usuarioID, p)
	if err != nil {
		if errors.Is(err, ErrGestorNoEncontrado) {
			httpx.Abort(c, http.StatusNotFound, httpx.CodeValidacion, "ese gestor no existe en esta empresa")
			return
		}
		h.error(c, err, "asignar-gestor")
		return
	}
	c.JSON(http.StatusOK, gin.H{"asignados": n})
}

// MiCartera GET /v1/cxc/mi-cartera — lo que le toca cobrar a quien está conectado.
func (h *Handler) MiCartera(c *gin.Context) {
	empresaID, rol, usuarioID, ok := h.claims(c)
	if !ok {
		return
	}
	lista, err := h.svc.MiCartera(c.Request.Context(), empresaID, rol, usuarioID, filtrosDeQuery(c))
	if err != nil {
		if errors.Is(err, ErrSinGestorPropio) {
			// 200 con la lista vacía y el motivo: no es un fallo, es que a esa persona nadie la
			// vinculó todavía. Un 403 la mandaría a pedir permisos que no son el problema.
			c.JSON(http.StatusOK, gin.H{
				"items": []Contrato{}, "total": 0, "sin_gestor_propio": true,
				"motivo": "su usuario todavía no está vinculado a un gestor de cobro. " +
					"El supervisor lo hace en Cuentas por cobrar › Gestores.",
			})
			return
		}
		h.error(c, err, "mi-cartera")
		return
	}
	if lista.Items == nil {
		lista.Items = []Contrato{}
	}
	c.JSON(http.StatusOK, lista)
}

// GuardarPlazoCredito PUT /v1/cxc/asociaciones/:id/plazo-credito
func (h *Handler) GuardarPlazoCredito(c *gin.Context) {
	empresaID, _, usuarioID, ok := h.claims(c)
	if !ok {
		return
	}
	var in struct {
		Dias int `json:"dias"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		httpx.Abort(c, http.StatusBadRequest, httpx.CodeReglaNegocio, "no se entendió el plazo")
		return
	}
	if err := h.svc.GuardarPlazoCredito(c.Request.Context(), empresaID, usuarioID, c.Param("id"), in.Dias); err != nil {
		h.error(c, err, "guardar-plazo-credito")
		return
	}
	c.JSON(http.StatusOK, gin.H{"dias": in.Dias})
}

// GuardarEncargado PUT /v1/cxc/asociaciones/:id/encargado
func (h *Handler) GuardarEncargado(c *gin.Context) {
	empresaID, _, usuarioID, ok := h.claims(c)
	if !ok {
		return
	}
	var in struct {
		GestorID string `json:"gestor_id"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		httpx.Abort(c, http.StatusBadRequest, httpx.CodeReglaNegocio, "no se entendió el gestor")
		return
	}
	n, err := h.svc.GuardarEncargadoDeAsociacion(c.Request.Context(), empresaID, usuarioID, c.Param("id"), in.GestorID)
	if err != nil {
		h.error(c, err, "guardar-encargado")
		return
	}
	// `adoptados` se devuelve para que la pantalla pueda decir cuántos contratos se movieron:
	// nombrar un encargado puede reasignar miles de una vez y eso no puede pasar en silencio.
	c.JSON(http.StatusOK, gin.H{"gestor_id": in.GestorID, "adoptados": n})
}

// EfectividadGestores GET /v1/cxc/gestores/efectividad?periodo=YYYY-MM (cxc.ver).
//
// Sin período toma el mes en curso del día de operación de Costa Rica: abrir la pantalla tiene
// que enseñar algo, no un formulario vacío.
func (h *Handler) EfectividadGestores(c *gin.Context) {
	empresaID, _, _, ok := h.claims(c)
	if !ok {
		return
	}
	// SIN PERÍODO, EL ÚLTIMO MES CON PAGOS, no el mes en curso.
	//
	// Abrir en el mes en curso parecía lo natural y mentía: el 22-dic-2026 la pantalla medía
	// diciembre —que no tenía un solo pago cargado— y mostraba 0 % de efectividad, mientras el
	// selector dibujaba «Noviembre 2026» porque ese era su único valor posible. Un gestor que
	// cobró el 40,8 % del mes aparecía en cero.
	periodo := c.Query("periodo")
	if periodo == "" {
		ultimo, err := h.svc.UltimoMesConPagos(c.Request.Context(), empresaID)
		if err != nil {
			h.error(c, err, "efectividad-gestores")
			return
		}
		periodo = ultimo
		if periodo == "" {
			periodo = hoyCR().Format("2006-01")
		}
	}
	rep, err := h.svc.EfectividadDeGestores(c.Request.Context(), empresaID, periodo)
	if err != nil {
		if errors.Is(err, ErrPeriodoInvalido) {
			httpx.Abort(c, http.StatusBadRequest, httpx.CodeValidacion, "el período va como AAAA-MM")
			return
		}
		h.error(c, err, "efectividad-gestores")
		return
	}
	c.JSON(http.StatusOK, rep)
}

// RepartirCartera POST /v1/cxc/contratos/repartir — pasarle a un gestor TODO lo que el filtro
// muestra. Permiso propio (`cxc.repartir_cartera`, mig 0146): mueve cientos de contratos de un
// clic, incluidos los que ya son de otra persona, y el sistema no guarda el dueño anterior.
//
// El filtro viaja en la query, idéntico al de la pantalla, para que lo que se reparte sea
// exactamente lo que el usuario está viendo.
func (h *Handler) RepartirCartera(c *gin.Context) {
	empresaID, rol, usuarioID, ok := h.claims(c)
	if !ok {
		return
	}
	var in asignarRequest
	if err := c.ShouldBindJSON(&in); err != nil {
		httpx.Abort(c, http.StatusBadRequest, httpx.CodeValidacion, "falta decir a quién pasan los contratos")
		return
	}
	if in.GestorID == "" {
		// Desasignar en masa borraría el trabajo del supervisor sin que nadie lo pidiera así.
		httpx.Abort(c, http.StatusBadRequest, httpx.CodeValidacion,
			"para quitarle el gestor a varios contratos, selecciónelos: al repartir hay que decir a quién pasan")
		return
	}
	p := AsignacionPedida{GestorID: in.GestorID, Filtro: filtrosDeQuery(c)}
	n, err := h.svc.AsignarGestor(c.Request.Context(), empresaID, rol, usuarioID, p)
	if err != nil {
		if errors.Is(err, ErrGestorNoEncontrado) {
			httpx.Abort(c, http.StatusNotFound, httpx.CodeValidacion, "ese gestor no existe en esta empresa")
			return
		}
		h.error(c, err, "repartir-cartera")
		return
	}
	c.JSON(http.StatusOK, gin.H{"asignados": n})
}

// DescargarCarteraMedida baja a un archivo la cartera del mes, contrato por contrato.
//
// Pedido por la Jefatura el 23-dic-2026 cuadrando la efectividad contra su Excel: «debería
// haber una parte para descargar la cartera, pero solo con permisos, para determinar y revisar
// cualquier pormenor». El permiso es `cxc.exportar_cartera` (migración 0147) y NO lo tiene
// nadie por omisión: el archivo sale del sistema con nombre y cédula de hasta 14.404 clientes.
//
// ── POR QUÉ PUNTO Y COMA Y BOM ──────────────────────────────────────────────────────────────
// Este archivo no va a un banco: lo abre una persona con doble clic en Excel, en una máquina en
// español. Sin el BOM, Excel lee los acentos como símbolos (García → GarcÃ­a); con coma como
// separador, un Excel en español mete toda la fila en la primera columna. El separador va
// declarado además en la primera línea (`sep=;`), que es lo que Excel lee para no adivinar.
func (h *Handler) DescargarCarteraMedida(c *gin.Context) {
	empresaID, _, _, ok := h.claims(c)
	if !ok {
		return
	}
	periodo := c.Query("periodo")
	if periodo == "" {
		ultimo, err := h.svc.UltimoMesConPagos(c.Request.Context(), empresaID)
		if err != nil {
			h.error(c, err, "descargar-cartera-medida")
			return
		}
		periodo = ultimo
		if periodo == "" {
			periodo = hoyCR().Format("2006-01")
		}
	}
	filas, err := h.svc.CarteraMedidaDelMes(c.Request.Context(), empresaID, periodo, c.Query("gestor_id"))
	if err != nil {
		if errors.Is(err, ErrPeriodoInvalido) {
			httpx.Abort(c, http.StatusBadRequest, httpx.CodeValidacion, "el período va como AAAA-MM")
			return
		}
		h.error(c, err, "descargar-cartera-medida")
		return
	}
	c.Header("Content-Type", "text/csv; charset=utf-8")
	c.Header("Content-Disposition", `attachment; filename="cartera-medida-`+periodo+`.csv"`)
	_, _ = c.Writer.WriteString("\ufeff")
	_, _ = c.Writer.WriteString("sep=;\n")
	w := csv.NewWriter(c.Writer)
	w.Comma = ';'
	_ = w.Write([]string{
		"Contrato", "Cliente", "Identificacion", "Gestor", "Asociacion", "Tipo de servicio",
		"Cuota", "Entra en la medicion", "Por que no entra",
		"Tramo al empezar el mes", "Dias de mora al empezar el mes",
		"Pagado en el mes", "Cobros del mes", "Saldo hoy",
	})
	for _, f := range filas {
		entra := "Si"
		if !f.Cobrable {
			entra = "No"
		}
		_ = w.Write([]string{
			f.Numero, f.Cliente, f.Identificacion, f.Gestor, f.Asociacion, f.TipoServicio,
			f.Cuota, entra, f.PorQueNo,
			f.TramoInicio, fmt.Sprint(f.DiasMoraInicio),
			f.PagadoEnElMes, fmt.Sprint(f.Cobros), f.SaldoHoy,
		})
	}
	w.Flush()
}
