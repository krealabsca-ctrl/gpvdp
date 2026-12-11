package nomina

// Estudio del COSTO CARGADO de la planilla, persona por persona (26-nov-2026).
//
// ── QUÉ RESPONDE Y POR QUÉ NO ALCANZABA EL DASHBOARD ─────────────────────────────────────────
//
// El dashboard de RRHH ya daba el costo real del MES y de la EMPRESA entera. Para decidir sobre
// la estructura de la planilla eso no alcanza: la pregunta es de quién y de qué se compone el
// costo, sostenido en el tiempo. Acá el mismo dato se abre por PERSONA y por DEPARTAMENTO sobre
// un RANGO de meses, y las cargas patronales se abren renglón por renglón con su porcentaje, que
// es lo que permite ver dónde está cada colón.
//
// ── LAS DOS COLUMNAS ─────────────────────────────────────────────────────────────────────────
//
// Un estudio de costo de planilla que solo mide lo que sale de la empresa está midiendo la mitad.
// La otra mitad es que cada uno de esos colones es un DERECHO de alguien: el aguinaldo que se
// provisiona, la cesantía que se acumula, los días de vacaciones que se ganan y la plata que
// entra a su cuenta de pensión. Por eso `DerechosAcumulados` va al lado de los montos y no en
// otra pantalla: separarlas convierte un estudio en un argumento.
//
// ── GUARDARRAÍL ──────────────────────────────────────────────────────────────────────────────
//
// Acá no hay ningún indicador de «ahorro por no reportar», ni base alternativa, ni comparación
// contra un régimen distinto. Lo que se mide es el costo REAL y COMPLETO sobre la base
// contributiva íntegra. Es la misma regla que ya gobierna el dashboard y el catálogo de
// conceptos.

// EstudioCostoPlanilla es el costo cargado de un rango de meses, abierto por persona.
type EstudioCostoPlanilla struct {
	// Desde y Hasta en "YYYY-MM"; Meses es cuántos meses CON CORRIDA entraron, no la
	// distancia del calendario: un rango de 12 meses con 3 corridas vale 3, y los promedios
	// se dividen entre eso. Contar meses de calendario infla cualquier promedio (es el mismo
	// defecto que ya se corrigió en el análisis de partidas).
	Desde string `json:"desde"`
	Hasta string `json:"hasta"`
	Meses int    `json:"meses"`

	Total         EstudioTotales        `json:"total"`
	Cargas        []EstudioCarga        `json:"cargas"`
	Departamentos []EstudioDepartamento `json:"departamentos"`
	Personas      []EstudioPersona      `json:"personas"`
}

// EstudioMontos son las cifras de dinero de un recorte (la empresa, un departamento, una
// persona). Todas son texto decimal: en este sistema el dinero nunca es float64.
type EstudioMontos struct {
	// Bruto EXCLUYE las colillas de tratamiento ADELANTO, igual que el dashboard: en jornada
	// mensual el adelanto es un pago a cuenta del salario que la liquidación ya devenga
	// íntegro, y sumarlo contaría el mes 1,5 veces.
	Bruto    string `json:"bruto"`
	BaseCCSS string `json:"base_ccss"`

	// Lo que sale del bolsillo de la empresa, en sus tres piezas.
	Patronal       string `json:"patronal"`
	Provisiones    string `json:"provisiones"`
	ProvAguinaldo  string `json:"prov_aguinaldo"`
	ProvVacaciones string `json:"prov_vacaciones"`
	ProvCesantia   string `json:"prov_cesantia"`
	CostoTotal     string `json:"costo_total"`

	// Lo que la persona recibe y lo que le descuentan.
	CCSSObrero string `json:"ccss_obrero"`
	Renta      string `json:"renta"`
	Neto       string `json:"neto"`

	// CostoPor100 son los colones de costo total por cada ₡100 de salario bruto. Es la cifra
	// comparable entre personas y departamentos: el monto absoluto solo dice quién gana más.
	CostoPor100 string `json:"costo_por_100"`
	// PromedioMensual es CostoTotal entre los meses CON CORRIDA del rango.
	PromedioMensual string `json:"promedio_mensual"`
}

// EstudioTotales es el recorte de toda la empresa.
type EstudioTotales struct {
	EstudioMontos
	Personas int `json:"personas"`
}

// EstudioDepartamento es el recorte de un departamento.
type EstudioDepartamento struct {
	EstudioMontos
	Departamento string `json:"departamento"`
	Personas     int    `json:"personas"`
	// PctDelCosto es cuánto del costo total de la planilla pesa este departamento.
	PctDelCosto string `json:"pct_del_costo"`
}

// EstudioCarga es un renglón de carga social con su peso, tal como se calculó.
//
// El nombre viene del detalle de la colilla —ya trae el porcentaje adentro— y no de una tabla
// aparte: así lo que se muestra es lo que de verdad se cobró, no lo que el parámetro dice hoy
// que se cobraría. Si alguien cambió un porcentaje a mitad de año, acá se ven los dos renglones.
type EstudioCarga struct {
	// Lado: PATRONAL (lo paga la empresa) u OBRERO (se le descuenta a la persona).
	Lado        string `json:"lado"`
	Nombre      string `json:"nombre"`
	Monto       string `json:"monto"`
	PctDelBruto string `json:"pct_del_bruto"`
}

// EstudioPersona es una persona con su costo y sus derechos.
type EstudioPersona struct {
	EstudioMontos
	EmpleadoID     string `json:"empleado_id"`
	Nombre         string `json:"nombre"`
	Identificacion string `json:"identificacion"`
	Departamento   string `json:"departamento"`
	Puesto         string `json:"puesto"`
	// SalarioBase es el de la colilla MÁS RECIENTE del rango, no el mayor ni el promedio: es
	// el que está vigente hoy y el que sirve para proyectar.
	SalarioBase string             `json:"salario_base"`
	Derechos    DerechosAcumulados `json:"derechos"`
}

// DerechosAcumulados es lo que la persona lleva ganado — la otra cara de cada colón del costo.
type DerechosAcumulados struct {
	// Provisionado EN EL RANGO CONSULTADO. NO es la liquidación legal: esa la calcula el
	// finiquito con la escala del Código de Trabajo (la cesantía tiene tope y tabla por años,
	// y el aguinaldo se liquida por su propio ciclo dic–nov). Acá se dice lo que el sistema
	// apartó, que es lo que corresponde a este rango, y la pantalla lo rotula como tal.
	AguinaldoProvisionado string `json:"aguinaldo_provisionado"`
	CesantiaProvisionada  string `json:"cesantia_provisionada"`

	// Vacaciones: NO salen de las provisiones sino del saldo DERIVADO de la antigüedad, con la
	// misma consulta que usan la pantalla de RRHH, el autoservicio y el finiquito. Se reusa y
	// no se copia a propósito: el saldo de vacaciones es un derecho laboral y dos fórmulas
	// distintas darían dos verdades.
	VacacionesDiasAcumulados  string `json:"vacaciones_dias_acumulados"`
	VacacionesDiasDisfrutados string `json:"vacaciones_dias_disfrutados"`
	VacacionesDiasPendientes  string `json:"vacaciones_dias_pendientes"`

	// AportePension es la plata que entró a la pensión de esta persona en el rango: IVM
	// obrero + IVM patronal + ROP. AporteFCL es el Fondo de Capitalización Laboral.
	//
	// Los renglones se identifican por el CÓDIGO del parámetro (IVM_OBR, IVM_PAT, ROP, FCL) y
	// no por el texto del nombre: el nombre lo puede editar la empresa desde Parámetros, y un
	// match por texto empezaría a devolver cero sin avisar. `Identificado` dice si se pudo
	// resolver; cuando es false la pantalla muestra «no identificado» en vez de un ₡0 que
	// parecería un dato.
	AportePension string `json:"aporte_pension"`
	AporteFCL     string `json:"aporte_fcl"`
	Identificado  bool   `json:"identificado"`
}

// CostoPersonaFila es la fila cruda que devuelve el repositorio por persona.
type CostoPersonaFila struct {
	EmpleadoID     string
	Nombre         string
	Identificacion string
	Departamento   string
	Puesto         string
	SalarioBase    string
	Bruto          string
	BaseCCSS       string
	CCSSObrero     string
	Renta          string
	Neto           string
	Patronal       string
	ProvAguinaldo  string
	ProvVacaciones string
	ProvCesantia   string
	// AportePension y AporteFCL vienen sumados del detalle, filtrando por los nombres que
	// corresponden a los códigos pedidos (ver DerechosAcumulados).
	AportePension string
	AporteFCL     string
}

// CargaFila es un renglón de carga agregado del detalle de las colillas.
type CargaFila struct {
	Lado   string
	Nombre string
	Monto  string
}

// Códigos de carga que componen el aporte a la pensión y el FCL. Viven acá y no sueltos en la
// consulta porque son una regla del dominio, no un detalle de SQL.
var (
	codigosPension = []string{"IVM_OBR", "IVM_PAT", "ROP"}
	codigosFCL     = []string{"FCL"}
)
