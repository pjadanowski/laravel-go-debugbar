package debugbar

import (
	"crypto/rand"
	"encoding/binary"
	"sync"
	"time"
)

// store keeps the last capacity records in a ring buffer. Records are added
// in the order of their ids, so the newest record has the greatest id.
type store struct {
	mu       sync.RWMutex
	capacity int
	ring     []*Record
	// next is where the next record goes; count is how many are kept.
	next, count int
	ids         idGenerator
}

func newStore(capacity int) *store {
	return &store{capacity: capacity, ring: make([]*Record, capacity)}
}

// add assigns rec an id and keeps it, dropping the oldest record when full.
// Before the record is visible, finish runs with the id, so ids grow in the
// order records become visible.
func (s *store) add(rec *Record, finish func(id string)) {
	s.mu.Lock()
	defer s.mu.Unlock()

	rec.ID = s.ids.next(time.Now())
	if finish != nil {
		finish(rec.ID)
	}
	s.ring[s.next] = rec
	s.next = (s.next + 1) % s.capacity
	if s.count < s.capacity {
		s.count++
	}
}

// list returns up to limit summaries, newest first, of the records whose id
// is greater than after (all when after is "").
func (s *store) list(after string, limit int) []Summary {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := []Summary{}
	for i := 0; i < s.count && len(out) < limit; i++ {
		rec := s.ring[(s.next-1-i+s.capacity)%s.capacity]
		if after != "" && rec.ID <= after {
			break
		}
		out = append(out, rec.Summary)
	}

	return out
}

// get returns the record with id, or nil.
func (s *store) get(id string) *Record {
	s.mu.RLock()
	defer s.mu.RUnlock()

	for i := 0; i < s.count; i++ {
		if rec := s.ring[i]; rec != nil && rec.ID == id {
			return rec
		}
	}

	return nil
}

// clear forgets every record.
func (s *store) clear() {
	s.mu.Lock()
	defer s.mu.Unlock()

	clear(s.ring)
	s.next, s.count = 0, 0
}

// idGenerator makes ULIDs: 26 characters of Crockford base32, a 48-bit
// millisecond time followed by 80 random bits. Within one millisecond the
// random part increases by one, so ids sort in the order they were made.
type idGenerator struct {
	lastMS uint64
	hi     uint16
	lo     uint64
}

const crockford = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

func (g *idGenerator) next(now time.Time) string {
	msNow := uint64(now.UnixMilli())
	if msNow <= g.lastMS {
		msNow = g.lastMS
		g.lo++
		if g.lo == 0 {
			g.hi++
		}
	} else {
		var random [10]byte
		_, _ = rand.Read(random[:])
		g.hi = binary.BigEndian.Uint16(random[:2])
		g.lo = binary.BigEndian.Uint64(random[2:])
		// Leave room to count up within the millisecond.
		g.hi &= 0x7fff
	}
	g.lastMS = msNow

	// 128 bits: 48 of time, 16 + 64 of randomness.
	var value [16]byte
	binary.BigEndian.PutUint16(value[0:2], uint16(msNow>>32))
	binary.BigEndian.PutUint32(value[2:6], uint32(msNow))
	binary.BigEndian.PutUint16(value[6:8], g.hi)
	binary.BigEndian.PutUint64(value[8:16], g.lo)

	return encodeULID(value)
}

// encodeULID writes 128 bits as 26 base32 characters, the first holding
// the top 3 bits.
func encodeULID(v [16]byte) string {
	hi := binary.BigEndian.Uint64(v[0:8])
	lo := binary.BigEndian.Uint64(v[8:16])
	var out [26]byte
	for i := 25; i >= 0; i-- {
		out[i] = crockford[lo&31]
		lo = lo>>5 | hi<<59
		hi >>= 5
	}

	return string(out[:])
}
