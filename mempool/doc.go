// Package mempool provides generic memory pools for common Go types
// to reduce garbage collection pressure and improve performance in high-throughput
// logging scenarios. It includes pools for pointers ([Pointer]), slices ([Slice]),
// and maps ([Map]) with clearing/zeroing and capacity management.
//
// This package is used extensively by golog to pool frequently allocated objects:
//
// Core objects:
//   - Message instances (via mempool.Pointer[Message])
//   - TextWriter, JSONWriter, and CallbackWriter instances
//
// Attribute objects:
//   - Attrib slices (via mempool.Slice[Attrib] with MinCap: 16)
//   - All attribute types: String, Strings, Int, Ints, Float, Floats, etc.
//   - Specialized types: UUID, UUIDs, JSON, Error, Errors, Time, Times
//
// The golog package maintains global pools for all these types and provides
// golog.DrainAllMemPools() for testing and cleanup.
//
// Example usage:
//
//	msg := messagePool.GetOrNew()
//	// ... use msg ...
//	messagePool.ZeroAndPutBack(msg)
//
//	attribs := attribsPool.GetOrMake(0, 16)
//	// ... use attribs slice ...
//	attribsPool.ClearAndPutBack(attribs)
package mempool
