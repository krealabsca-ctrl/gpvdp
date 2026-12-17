// Package shared contiene utilidades transversales (auditoría, etc.).
package shared

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/zap"
)

// Evento describe un registro de auditoría (append-only). Los punteros nil => NULL.
type Evento struct {
	EmpresaID *string
	Entidad   string
	EntidadID *string
	Accion    string
	UsuarioID *string
	// ValorAnterior es cómo estaba la cosa ANTES del acto. Opcional: hay actos que no pisan nada
	// (crear) y otros donde leer el estado previo costaría una consulta que no vale la pena.
	//
	// Donde sí importa es donde un número se REEMPLAZA. «Juan puso ₡5.000.000» no contesta la
	// pregunta que se hace en la reunión, que es «¿quién me bajó el presupuesto?»: sin el monto de
	// antes no se sabe si subió, bajó o lo dejó igual. Y en un borrado es la única oportunidad de
	// dejar constancia de cuánto era, porque la fila deja de existir.
	ValorAnterior any
	ValorNuevo    any
}

// Audit escribe eventos en auditoria_evento (tabla inmutable, spec §26).
type Audit struct {
	pool *pgxpool.Pool
	log  *zap.Logger
}

// NewAudit construye el escritor de auditoría.
func NewAudit(pool *pgxpool.Pool, log *zap.Logger) *Audit {
	return &Audit{pool: pool, log: log}
}

// Registrar inserta un evento. Es best-effort: si falla, loguea y no interrumpe la petición.
//
// Tolera un *Audit nil: la auditoría es un efecto de borde y su ausencia no debe tumbar la
// operación que la invoca (en producción siempre se inyecta; en pruebas no siempre).
func (a *Audit) Registrar(ctx context.Context, ev Evento) {
	if a == nil || a.pool == nil {
		return
	}

	const q = `
		INSERT INTO auditoria_evento (empresa_id, entidad, entidad_id, accion, valor_anterior, valor_nuevo, usuario_id)
		VALUES ($1::uuid, $2, $3::uuid, $4, $5::jsonb, $6::jsonb, $7::uuid)`
	if _, err := a.pool.Exec(ctx, q, ev.EmpresaID, ev.Entidad, a.entidadID(ev), ev.Accion,
		aJSON(ev.ValorAnterior), aJSON(ev.ValorNuevo), ev.UsuarioID); err != nil {
		a.log.Error("auditoria: no se pudo registrar evento",
			zap.String("accion", ev.Accion), zap.String("entidad", ev.Entidad), zap.Error(err))
	}
}

// entidadID devuelve el id solo si es un UUID; si no, NULL y una advertencia en el log.
//
// `auditoria_evento.entidad_id` es de tipo uuid, así que una clave de negocio que no lo sea
// —«2026-01», «CRC»— hace fallar el INSERT ENTERO. Y como Registrar es best-effort, el evento se
// perdía en silencio: el sistema creía que estaba auditando y no auditaba nada. Así se perdieron
// TODOS los eventos de `presupuesto_ingreso` y de `politica_caja` hasta el 15-dic-2026 (medido:
// cero filas de esas dos entidades en una base con 26 eventos de presupuesto de gasto).
//
// Entre perder el evento entero y perder el id, se pierde el id: la acción, el usuario, la fecha y
// el valor siguen siendo la mayor parte de lo que una auditoría necesita. El log queda para que un
// llamador nuevo con el mismo error se note en vez de desaparecer.
func (a *Audit) entidadID(ev Evento) *string {
	if ev.EntidadID == nil || *ev.EntidadID == "" {
		return nil
	}
	if !esUUID(*ev.EntidadID) {
		a.log.Warn("auditoria: entidad_id no es un UUID; se guarda el evento sin él",
			zap.String("accion", ev.Accion), zap.String("entidad", ev.Entidad),
			zap.String("entidad_id", *ev.EntidadID))
		return nil
	}
	return ev.EntidadID
}

// aJSON serializa un valor para la columna jsonb. nil => NULL.
func aJSON(v any) any {
	if v == nil {
		return nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	return string(b)
}

// esUUID reconoce la forma canónica 8-4-4-4-12 en hexadecimal.
//
// Es estricta a propósito: comprobar solo el largo y los guiones dejaría pasar una cadena que
// PostgreSQL igual rechaza, y el evento se perdería como antes.
func esUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i := 0; i < 36; i++ {
		c := s[i]
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if c != '-' {
				return false
			}
			continue
		}
		esHex := (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
		if !esHex {
			return false
		}
	}
	return true
}
