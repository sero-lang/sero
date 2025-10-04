package tokens

// INT - integer literal
// Int - integer type
// and so on
const (
	INT_TYPE     = "Int"
	INT          = "INT"
	STRING_TYPE  = "Str"
	STRING       = "STRING"
	BOOL_TYPE    = "Bool"
	TRUE         = "true"
	FALSE        = "false"
	SYMBOL_TYPE  = "Symbol"
	SYMBOL       = "SYMBOL"
	KEYWORD_TYPE = "Keyword"
	KEYWORD      = "KEYWORD"
	LIST_TYPE    = "List"
	VEC_TYPE     = "Vec"
	MAP_TYPE     = "Map"
	NEW_LINE     = "\n"
	SPACE        = " "
	INDENT       = "\t"
	LPAREN       = "("
	RPAREN       = ")"
	LBRACE       = "{"
	RBRACE       = "}"
	LBRACKET     = "["
	RBRACKET     = "]"
	SLASH        = "\\"
	QUOTE        = "'"
	BACKQUOTE    = "`"
	TILD         = "~"
	NIL          = "nil"
	NIL_TYPE     = "Nil"
	SPREAD       = ".."
	EOF          = "EOF"
	STRUCT       = "STRUCT"
	ILLEGAL      = "ILLEGAL"
)

type Token struct {
	Type     string
	Line     int
	Col      int
	Literal  string
	FilePath string
}
