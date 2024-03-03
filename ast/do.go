package ast

type Do struct {
	Body []Node
}

func (d *Do) TokenLiteral() string {
	return "do"
}

func (d *Do) String() string {
	return "do"
}
