// Package engine is goowee's reactive core and the contract between it and
// the renderers: signals, the scheduler and its mutations, component frames,
// and the node types with every field the DOM renderer, the SSR renderer and
// gooweetest read.
//
// It is internal so that apps can't reach into it. The public API is the core
// package, which re-exports the parts apps use (Signal, Node, Component,
// EventData, Ref, …) as aliases and thin wrappers. Packages inside goowee use
// this package directly when they need more than that.
package engine
