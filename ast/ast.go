package ast

// rename it to ASTNode?
type Node interface {
	TokenLiteral() string
	String() string
}
