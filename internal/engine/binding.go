package engine

type SignalAccessor interface {
	Value() any
	Subscribe(func()) func()
}
