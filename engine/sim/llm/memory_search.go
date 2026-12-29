package llm

import (
	"context"
	"time"
)

// memory_search.go — the memory-search capability the recall observation
// tool needs. Mirrors the llm.Client split: the interface lives here (the
// shared low-level package both handlers and memapi depend on), the HTTP
// implementation lives in llm/memapi, and the consumer is
// handlers.RegisterRecall. ZBBS-WORK-321 (port of v1's recall tool).

// MemoryHit is one note-grouped result from a memory search: the
// best-matching chunk for a (namespace, source_file), plus its similarity
// and how many chunks of that note matched. Mirrors v1's searchMemoryHit
// (engine/agent_client.go).
//
// CreatedAt is when the note was written (the documents row's created_at,
// LLM-390) — recall renders it as the memory's age ("From two days ago —
// <topic>"). Zero when the API predates the field or the hit is a raw ingest
// with no documents row; callers must treat zero as unknown, not 1970.
type MemoryHit struct {
	SourceFile string
	Heading    string
	ChunkText  string
	Namespace  string
	Similarity float64
	ChunkCount int
	CreatedAt  time.Time
}

// MemorySearcher is the narrow capability recall needs: a semantic search
// over a SINGLE namespace's notes/dreams/impressions. Scoping is the
// caller's responsibility — recall passes the acting NPC's own namespace,
// never "*", so an NPC can only remember its own memory.
//
// SlugPrefix narrows the search below the namespace to source_files under a
// prefix (LLM-355/356): a shared-VA NPC's memory lives at "<name>/memory/…"
// inside one shared namespace (salem-vendor), so recall passes "<name>/" to
// keep each NPC from remembering another's. Empty = whole namespace (a
// dedicated-VA NPC owns its namespace outright, so its recall spans notes,
// dreams, and impressions). Passing it is mandatory at the type level so a
// caller can't silently forget the isolation.
//
// Implemented by llm/memapi.Client. An empty result is NOT an error.
type MemorySearcher interface {
	SearchMemory(ctx context.Context, search MemorySearch) ([]MemoryHit, error)
}

// MemorySearch is one search of recall.
type MemorySearch struct {
	Namespace  string
	Query      string
	SlugPrefix string // see MemorySearcher; "" is the whole namespace
	// Village is another village by its name: only what he has from there is searched, with
	// what he thinks of its people. "" is home: all but what he has from other villages. There
	// is no search of both, because two villages have people of the same names, and the notes
	// often leave out the village (LLM-1548, LLM-1550).
	Village string
	Limit   int
}

// OwnNotesSearcher is the search the engine runs FOR an NPC when it comes
// somewhere or meets somebody (handlers/own_notes.go, LLM-1374), where
// MemorySearcher is the search the NPC asks for with recall. Two things differ:
//
//   - The notes it returns are not marked as read. A read resets a note's decay
//     age and keeps it from memorize's least-recently-used prune, so a search
//     that nobody asked for would hold the same few notes forever.
//   - It returns nothing when the API could only match words (an embeddings
//     outage). Those scores are on another scale, so a cutoff on them means
//     nothing.
//
// The arguments, the scoping rule and "an empty result is not an error" are
// MemorySearcher's.
type OwnNotesSearcher interface {
	SearchOwnNotes(ctx context.Context, namespace, query, slugPrefix string, limit int) ([]MemoryHit, error)
}
