package tokens

const (
	INT        = "INT"
	STRING     = "STRING"
	TRUE       = "true"
	FALSE      = "false"
	SYMBOL     = "SYMBOL"
	KEYWORD    = "KEYWORD"
	DOT        = "."
	PREFIX_DOT = "PREFIX_DOT"
	NEW_LINE   = "\n"
	SPACE      = " "
	INDENT     = "INDENT"
	LPAREN     = "("
	RPAREN     = ")"
	LBRACE     = "{"
	RBRACE     = "}"
	LBRACKET   = "["
	RBRACKET   = "]"
	SLASH      = "\\"
	QUOTE      = "'"
	BACKQUOTE  = "`"
	TILD       = "~"
	UNIT       = "unit"
	SPREAD     = ".."
	EOF        = "EOF"
	STRUCT     = "STRUCT"
	ILLEGAL    = "ILLEGAL"
)

type Token struct {
	Type     string
	Line     int
	Col      int
	Literal  string
	FilePath string
}
