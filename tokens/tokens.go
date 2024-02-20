package tokens

const (
	INT          = "INT"
	STRING       = "STRING"
	TRUE         = "true"
	FALSE        = "false"
	SYMBOL       = "SYMBOL"
	KNOWN_SYMBOL = "KNOWN_SYMBOL"
	KEYWORD      = "KEYWORD"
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
	EOF          = "EOF"
	ILLEGAL      = "ILLEGAL"
)

type Token struct {
	Type    string
	Line    int
	Col     int
	Literal string
}
