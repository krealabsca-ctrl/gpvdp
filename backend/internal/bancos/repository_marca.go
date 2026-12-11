package bancos

// La marca de cada empresa, del lado de los datos. El porqué está en marca.go.

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// MarcaDeLaEmpresa devuelve el color y si hay logotipo, SIN traerse los bytes.
//
// Los bytes se piden aparte a propósito: esto lo consulta el shell en cada carga de la
// aplicación, y arrastrar medio megabyte de imagen en una respuesta JSON —codificada en base64,
// un tercio más grande— por un dato que solo dice «sí hay logo» sería pagar el archivo entero
// cada vez.
func (r *pgRepository) MarcaDeLaEmpresa(ctx context.Context, empresaID string) (MarcaDeEmpresa, error) {
	const q = `
		SELECT id::text, nombre,
		       COALESCE(color_marca, ''),
		       logo IS NOT NULL,
		       COALESCE(logo_nombre, ''),
		       COALESCE(logo_tipo, ''),
		       COALESCE(to_char(marca_actualizada_en, 'YYYYMMDD"T"HH24MISS'), '')
		  FROM empresa
		 WHERE id = $1::uuid`
	var m MarcaDeEmpresa
	err := r.pool.QueryRow(ctx, q, empresaID).Scan(&m.EmpresaID, &m.Empresa, &m.ColorMarca,
		&m.TieneLogo, &m.LogoNombre, &m.LogoTipo, &m.ActualizadaEn)
	if err == pgx.ErrNoRows {
		return MarcaDeEmpresa{}, ErrEmpresaNoEncontrada
	}
	if err != nil {
		return MarcaDeEmpresa{}, fmt.Errorf("bancos: marca de la empresa: %w", err)
	}
	return m, nil
}

// LogoDeLaEmpresa trae los bytes del logotipo.
func (r *pgRepository) LogoDeLaEmpresa(ctx context.Context, empresaID string) (LogoDeEmpresa, error) {
	const q = `
		SELECT logo, COALESCE(logo_tipo, ''), COALESCE(logo_nombre, '')
		  FROM empresa
		 WHERE id = $1::uuid AND logo IS NOT NULL`
	var l LogoDeEmpresa
	err := r.pool.QueryRow(ctx, q, empresaID).Scan(&l.Contenido, &l.Tipo, &l.Nombre)
	if err == pgx.ErrNoRows {
		return LogoDeEmpresa{}, ErrSinLogo
	}
	if err != nil {
		return LogoDeEmpresa{}, fmt.Errorf("bancos: logotipo de la empresa: %w", err)
	}
	return l, nil
}

// GuardarColorMarca escribe el color. Vacío lo borra y la empresa vuelve al verde del grupo.
func (r *pgRepository) GuardarColorMarca(ctx context.Context, empresaID, color string) error {
	const q = `
		UPDATE empresa
		   SET color_marca = NULLIF($2, ''),
		       marca_actualizada_en = now()
		 WHERE id = $1::uuid`
	ct, err := r.pool.Exec(ctx, q, empresaID, color)
	if err != nil {
		return fmt.Errorf("bancos: guardar color de marca: %w", err)
	}
	if ct.RowsAffected() == 0 {
		return ErrEmpresaNoEncontrada
	}
	return nil
}

// GuardarLogo reemplaza el logotipo de la empresa.
func (r *pgRepository) GuardarLogo(ctx context.Context, empresaID, tipo, nombre string, contenido []byte) error {
	const q = `
		UPDATE empresa
		   SET logo = $2, logo_tipo = $3, logo_nombre = $4,
		       marca_actualizada_en = now()
		 WHERE id = $1::uuid`
	ct, err := r.pool.Exec(ctx, q, empresaID, contenido, tipo, nombre)
	if err != nil {
		return fmt.Errorf("bancos: guardar logotipo: %w", err)
	}
	if ct.RowsAffected() == 0 {
		return ErrEmpresaNoEncontrada
	}
	return nil
}

// BorrarLogo quita el logotipo. La empresa vuelve a la insignia del grupo.
//
// Los tres campos se limpian JUNTOS: la restricción de la tabla exige que bytes y tipo vayan o no
// vayan los dos, y dejar el nombre huérfano haría creer que todavía hay un archivo.
func (r *pgRepository) BorrarLogo(ctx context.Context, empresaID string) error {
	const q = `
		UPDATE empresa
		   SET logo = NULL, logo_tipo = NULL, logo_nombre = NULL,
		       marca_actualizada_en = now()
		 WHERE id = $1::uuid`
	ct, err := r.pool.Exec(ctx, q, empresaID)
	if err != nil {
		return fmt.Errorf("bancos: borrar logotipo: %w", err)
	}
	if ct.RowsAffected() == 0 {
		return ErrEmpresaNoEncontrada
	}
	return nil
}
