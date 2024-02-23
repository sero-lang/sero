package object

type Object interface {
	Type() string
	Inspect() string
}

type Reducer func(Object, Object) Object
