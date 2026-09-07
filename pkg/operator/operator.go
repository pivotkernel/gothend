package operator

type Operation string

// Filters are used as a suffix of a field name:
// | Filter              | Description                       | SQL Construction                |
// | ------------------- | --------------------------------- | ------------------------------- |
// | eq                  | Equal                             | = value                         |
// | ne                  | Not equal                         | != value                        |
// | lt                  | Less than                         | < value                         |
// | gt                  | Greater than                      | > value                         |
// | lte                 | Less than or equal to             | <= value                        |
// | gte                 | Greater than or equal to          | >= value                        |
// | in                  | Included in an array              | IN (value)                      |
// | nin                 | Not included in an array          | NOT IN (value)                  |
// | contains            | Contains                          | LIKE '%value%'                  |
// | ncontains           | Doesn't contain                   | NOT LIKE '%value%'              |
// | containss           | Contains, case sensitive          | LIKE BINARY '%value%'           |
// | ncontainss          | Doesn't contain, case sensitive   | NOT LIKE BINARY '%value%'       |
// | null                | Is null or not null               | IS NULL / IS NOT NULL           |
// | startswith          | Starts with                       | LIKE 'value%'                   |
// | nstartswith         | Doesn't start with                | NOT LIKE 'value%'               |
// | startswiths         | Starts with, case sensitive       | LIKE BINARY 'value%'            |
// | nstartswiths        | Doesn't start with, case sensitive| NOT LIKE BINARY 'value%'        |
// | endswith            | Ends with                         | LIKE '%value'                   |
// | nendswith           | Doesn't end with                  | NOT LIKE '%value'               |
// | endswiths           | Ends with, case sensitive         | LIKE BINARY '%value'            |
// | nendswiths          | Doesn't end with, case sensitive  | NOT LIKE BINARY '%value'        |
// | between             | Between two values                | BETWEEN value1 AND value2       |
// | betweeneq           | Between or equal to two values    | BETWEEN value1 AND value2       |
// | ------------------- | --------------------------------- | ------------------------------- |

const (
	Equal        Operation = "eq"
	NotEqual     Operation = "ne"
	In           Operation = "in"
	NotIn        Operation = "nin"
	Contains     Operation = "contains"
	NotContains  Operation = "ncontains"
	ContainsS    Operation = "containss"
	NotContainsS Operation = "ncontainss"
	Gt           Operation = "gt"
	Gte          Operation = "gte"
	Lt           Operation = "lt"
	Lte          Operation = "lte"
	Startswith   Operation = "startswith"
	Nstartswith  Operation = "nstartswith"
	Startswiths  Operation = "startswiths"
	Nstartswiths Operation = "nstartswiths"
	Endswith     Operation = "endswith"
	Nendswith    Operation = "nendswith"
	Endswiths    Operation = "endswiths"
	Nendswiths   Operation = "nendswiths"
	IsNull       Operation = "null"
	Between      Operation = "between"
	BetweenEq    Operation = "betweeneq"
)
