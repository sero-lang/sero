package ast

// rename it to ASTNode?
type Node interface {
	TokenLiteral() string
	String() string
}

// todo: clean this mess
type Program struct {
	Value []Node
}

func (p *Program) TokenLiteral() string {
	return "PROGRAM"
}

func (p *Program) String() string {
	return "PROGRAM"
}
