package cxc

// LA SALIDA DEL VENDEDOR (mig 0154).
//
// «Por data existen vendedores que existen pero ya no son operativos en la empresa» (Jefatura,
// 29-dic-2026). De los 88 del catálogo, 61 tienen su última venta antes de 2026 —el más viejo,
// abril de 2017—.
//
// LA REGLA DE PLATA, decidida ese mismo día: quien se va comisiona lo que entró HASTA SU FECHA
// DE SALIDA, ni un colón después. No es «deja de comisionar» ni «sigue comisionando»: es un
// corte con fecha, y por eso la fecha es obligatoria.
//
// DÓNDE SE APLICA EL CORTE. En una sola función —HastaEfectivoDe— que llaman las dos puertas
// por las que se calcula plata de un vendedor: el arrastre (que alimenta el cuadro de
// comisiones y la pantalla del vendedor) y el detalle contrato por contrato. Si cada una
// recortara por su cuenta, el día que una se olvidara el cuadro y su detalle dirían cifras
// distintas, y esa es justo la contradicción que el detalle existe para impedir.

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// MarcarSalidaVendedor lo saca de la operación con la fecha en que se fue.
//
// LA FECHA ES OBLIGATORIA y el CHECK de la tabla la hace inevitable. Sin ella, el motor de
// comisiones tendría que elegir entre pagarle todo o no pagarle nada, y las dos son decisiones
// de plata que nadie tomó.
func (r *pgRepository) MarcarSalidaVendedor(ctx context.Context, empresaID, vendedorID,
	fecha string) error {

	if fecha == "" {
		return errors.New("hay que decir desde qué día dejó de estar: es la fecha hasta la que comisiona")
	}
	d, err := time.Parse("2006-01-02", fecha)
	if err != nil {
		return errors.New("la fecha de salida no se entiende; va como AAAA-MM-DD")
	}
	// Una salida futura dejaría a alguien marcado como ido mientras sigue vendiendo, y su
	// comisión se cortaría en una fecha que todavía no llegó.
	if d.After(time.Now().AddDate(0, 0, 1)) {
		return errors.New("la fecha de salida no puede ser futura")
	}

	ct, err := r.pool.Exec(ctx, `
		UPDATE cxc_vendedor
		   SET activo = false, fecha_salida = $3::date, actualizado_en = now()
		 WHERE id = $2::uuid AND empresa_id = $1::uuid`, empresaID, vendedorID, fecha)
	if err != nil {
		return fmt.Errorf("cxc: marcar la salida: %w", err)
	}
	if ct.RowsAffected() == 0 {
		return errors.New("ese vendedor no existe en esta empresa")
	}
	return nil
}

// ReactivarVendedor lo devuelve a la operación y le borra la fecha de salida.
//
// EXISTE PORQUE DESACTIVAR NO PUEDE SER DE UNA SOLA DIRECCIÓN. Ya pasó en este ERP con los
// departamentos: el botón de reactivar estaba, pero la lista de donde salía filtraba a los
// inactivos, así que no se dibujaba nunca y no había vuelta atrás. Acá el catálogo trae a
// todos y el filtro es del usuario.
func (r *pgRepository) ReactivarVendedor(ctx context.Context, empresaID, vendedorID string) error {
	ct, err := r.pool.Exec(ctx, `
		UPDATE cxc_vendedor
		   SET activo = true, fecha_salida = NULL, actualizado_en = now()
		 WHERE id = $2::uuid AND empresa_id = $1::uuid`, empresaID, vendedorID)
	if err != nil {
		return fmt.Errorf("cxc: reactivar vendedor: %w", err)
	}
	if ct.RowsAffected() == 0 {
		return errors.New("ese vendedor no existe en esta empresa")
	}
	return nil
}

// SalidaDelVendedor: la fecha en que se fue, vacía si sigue activo.
func (r *pgRepository) SalidaDelVendedor(ctx context.Context, empresaID, vendedorID string) (
	string, error) {

	var fecha string
	err := r.pool.QueryRow(ctx, `
		SELECT COALESCE(to_char(fecha_salida, 'YYYY-MM-DD'), '')
		  FROM cxc_vendedor WHERE id = $2::uuid AND empresa_id = $1::uuid`,
		empresaID, vendedorID).Scan(&fecha)
	if err != nil {
		return "", fmt.Errorf("cxc: salida del vendedor: %w", err)
	}
	return fecha, nil
}

// HastaEfectivoDe recorta el final del período a la fecha de salida del vendedor.
//
// Devuelve el «hasta» que de verdad se debe mirar y la fecha de salida (vacía si sigue activo).
//
// EL RECORTE VA AL FINAL Y NO AL PRINCIPIO: lo que entró ANTES de que se fuera es suyo, venga
// de la cosecha que venga. Si salió el 15 de noviembre y se pide noviembre entero, su período
// es del 1 al 15. Y si salió antes del período que se mira, el «hasta» queda por detrás del
// «desde»: la consulta no trae nada y la planilla no lo lista, que es lo correcto —no tiene
// nada que cobrar de ese mes.
func (r *pgRepository) HastaEfectivoDe(ctx context.Context, empresaID, vendedorID, hasta string) (
	string, string, error) {

	salida, err := r.SalidaDelVendedor(ctx, empresaID, vendedorID)
	if err != nil {
		return hasta, "", err
	}
	if salida == "" {
		return hasta, "", nil
	}
	if salida < hasta {
		return salida, salida, nil
	}
	return hasta, salida, nil
}
