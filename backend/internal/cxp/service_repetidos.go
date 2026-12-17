package cxp

import (
	"context"
	"fmt"
	"strings"
)

// Repetidos lista los grupos de facturas repetidas, los accionables primero.
func (s *Service) Repetidos(ctx context.Context, empresaID string) ([]GrupoRepetido, error) {
	return s.repo.Repetidos(ctx, empresaID)
}

// GrupoRef identifica un grupo de repetidas: la coincidencia, no sus documentos.
type GrupoRef struct {
	ProveedorID  string `json:"proveedor_id"`
	Total        string `json:"total"`
	Moneda       string `json:"moneda"`
	FechaEmision string `json:"fecha_emision"`
}

// AnularRepetida anula UNA factura de un grupo de repetidas, dejando escrito por qué.
//
// ── LOS DOS GUARDARRAÍLES, Y POR QUÉ ────────────────────────────────────────────────────────
//
//  1. El documento tiene que ser DEL GRUPO. La pantalla manda el id junto con el grupo, y acá se
//     comprueba contra la base: un id mal copiado anularía la factura de otro proveedor, y una
//     factura anulada por error es un proveedor que no cobra.
//
//  2. No se anula la ÚLTIMA que queda. El repetido es que SOBRE una, no que sobren todas: el
//     proveedor entregó algo y esa entrega se le debe. Si de verdad no va ninguna, se anulan desde
//     el expediente una por una, que es donde queda claro que se están anulando todas.
//
// El motivo se guarda en el documento (no solo en el log) porque dentro de un mes nadie va a
// recordar por qué esta factura está anulada, y el expediente es lo que se mira.
func (s *Service) AnularRepetida(ctx context.Context, empresaID string, g GrupoRef, documentoID, nota, usuarioID string) (Documento, error) {
	ids, err := s.repo.DocumentosDelGrupo(ctx, empresaID, g.ProveedorID, g.Total, g.Moneda, g.FechaEmision)
	if err != nil {
		return Documento{}, err
	}
	if len(ids) == 0 {
		return Documento{}, ErrGrupoRepetidoNoExiste
	}
	var esDelGrupo bool
	for _, id := range ids {
		if id == documentoID {
			esDelGrupo = true
			break
		}
	}
	if !esDelGrupo {
		return Documento{}, ErrDocumentoNoEsDelGrupo
	}
	if len(ids) == 1 {
		return Documento{}, ErrUltimaDelGrupo
	}

	motivo := strings.TrimSpace(nota)
	if motivo == "" {
		motivo = "repetida: el proveedor tiene otra factura por el mismo monto el mismo día"
	}
	// Quién la anuló y por cuál queda en el texto: es lo que alguien va a querer saber después.
	motivo = fmt.Sprintf("%s (%d facturas de %s %s el %s)",
		motivo, len(ids), g.Moneda, g.Total, g.FechaEmision)
	return s.AnularConMotivo(ctx, empresaID, documentoID, motivo, usuarioID)
}

// MarcarRepetidoRevisado da un grupo por bueno para que deje de aparecer en la lista.
//
// Hace falta porque la mayoría de los grupos NO son errores: sin esto, los 53 grupos de
// proveedores de tarifa fija se quedan en la lista para siempre y la pantalla deja de mirarse.
// El descarte solo tapa el grupo MIENTRAS NO CREZCA: si llega una factura más, vuelve a salir,
// porque esa es justamente la que nadie revisó.
func (s *Service) MarcarRepetidoRevisado(ctx context.Context, empresaID string, g GrupoRef, nota, usuarioID string) error {
	ids, err := s.repo.DocumentosDelGrupo(ctx, empresaID, g.ProveedorID, g.Total, g.Moneda, g.FechaEmision)
	if err != nil {
		return err
	}
	if len(ids) < 2 {
		return ErrGrupoRepetidoNoExiste
	}
	if err := s.repo.MarcarRepetidoRevisado(ctx, empresaID, g.ProveedorID, g.Total, g.Moneda,
		g.FechaEmision, len(ids), strings.TrimSpace(nota), usuarioID); err != nil {
		return err
	}
	// El evento cuelga del PROVEEDOR, no de un documento: lo que se revisó es la coincidencia, y
	// ninguno de los documentos del grupo es más dueño del hecho que los otros.
	s.auditarEntidad(ctx, empresaID, "proveedor", g.ProveedorID, "REVISAR_REPETIDO", usuarioID)
	return nil
}

// motivoDeRepetida arma el texto que queda guardado EN EL DOCUMENTO, no solo en el log.
//
// Lleva el monto, la fecha y cuántas facturas eran porque dentro de un mes nadie va a recordar
// por qué esta factura está anulada, y el expediente es lo que se mira. Sin esos tres datos
// «repetida» no se puede verificar contra nada; con ellos, quien revise después puede buscar las
// otras y confirmar que la decisión fue la correcta.
func motivoDeRepetida(nota string, cuantas int, moneda, total, fecha string) string {
	motivo := strings.TrimSpace(nota)
	if motivo == "" {
		motivo = "repetida: el proveedor tiene otra factura por el mismo monto el mismo día"
	}
	return fmt.Sprintf("%s (%d facturas de %s %s el %s)", motivo, cuantas, moneda, total, fecha)
}
