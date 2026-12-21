package tokens

const (
	INT         = "INT"
	FLOAT       = "FLOAT"
	STRING      = "STRING"
	TRUE        = "true"
	FALSE       = "false"
	SYMBOL      = "SYMBOL"
	KEYWORD     = "KEYWORD"
	DOT         = "."
	PREFIX_DOT  = "PREFIX_DOT"
	NEW_LINE    = "\n"
	SPACE       = " "
	INDENT      = "INDENT"
	LPAREN      = "("
	RPAREN      = ")"
	LBRACE      = "{"
	RBRACE      = "}"
	LBRACKET    = "["
	RBRACKET    = "]"
	SLASH       = "\\"
	QUOTE       = "'"
	BACKQUOTE   = "`"
	TILD        = "~"
	NIL         = "Nil"
	SPREAD      = ".."
	DOC_COMMENT = "DOC_COMMENT"
	COMMENT     = "COMMENT"
	SHEBANG     = "SHEBANG"
	EOF         = "EOF"
	STRUCT      = "STRUCT"
	ILLEGAL     = "ILLEGAL"
)

type Token struct {
	Type     string
	Line     int
	Col      int
	EndLine  int // 1-based inclusive end line (0 when unset)
	EndCol   int // 1-based exclusive end column (0 when unset)
	Literal  string
	FilePath string
}
