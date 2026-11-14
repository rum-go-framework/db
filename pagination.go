package db

const (
	// DefaultLimit applies when the requested limit is missing or invalid.
	DefaultLimit = 50
	// MaxLimit bounds the page size a client can request.
	MaxLimit = 100
)

// Page is a limit/offset window, ready to pass to a LIMIT/OFFSET query.
type Page struct {
	Offset int
	Limit  int
}

// NewPage clamps client input: negative offsets become 0, limits outside
// 1..MaxLimit fall back to DefaultLimit.
func NewPage(offset, limit int) Page {
	if offset < 0 {
		offset = 0
	}
	if limit <= 0 || limit > MaxLimit {
		limit = DefaultLimit
	}
	return Page{Offset: offset, Limit: limit}
}

// PageInfo describes a returned page against the total row count.
type PageInfo struct {
	Page
	Total int64
}

// HasNext reports whether rows remain after this page.
func (p PageInfo) HasNext() bool { return int64(p.Offset+p.Limit) < p.Total }

// HasPrev reports whether rows precede this page.
func (p PageInfo) HasPrev() bool { return p.Offset > 0 }
