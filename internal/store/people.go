package store

import (
	"context"
	"slices"
	"strings"
)

// Person is someone to write to, as the mail kept knows them: the address, the name they
// last came with, and how often and how lately they were written to or heard from.
type Person struct {
	Name   string `json:"name"`
	Email  string `json:"email"`
	score  int
	last   int64
	nameAt int64 // when it last came with the name it has
}

// People finds whom to write to by what is typed: the start of the address, or of a word of
// the name, case aside. Those the account has written to come first, three times over each
// message, then those it has heard from; between equals, the one met most lately. Spam and
// the bin are left out. Nothing typed finds nobody.
func (s *Store) People(ctx context.Context, typed string, limit int) ([]Person, error) {
	typed = strings.ToLower(strings.TrimSpace(typed))
	if typed == "" || limit < 1 {
		return []Person{}, nil
	}
	like := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(typed)
	rows, err := s.db.QueryContext(ctx, `
		WITH met(name, email, weight, at) AS (
			SELECT coalesce(json_extract(r.value, '$.name'), ''), json_extract(r.value, '$.email'), 3, m.received
			FROM messages m, json_each(m.recipients) r
			WHERE EXISTS (SELECT 1 FROM message_labels WHERE message = m.message AND label = 'SENT')
			UNION ALL
			SELECT from_name, from_email, 1, received FROM messages m
			WHERE NOT EXISTS (SELECT 1 FROM message_labels WHERE message = m.message AND label IN ('SENT', 'SPAM', 'TRASH'))
		)
		SELECT name, email, sum(weight), max(at) FROM met
		WHERE email <> '' AND (lower(email) LIKE ?1 || '%' ESCAPE '\' OR lower(name) LIKE ?1 || '%' ESCAPE '\'
			OR lower(name) LIKE '% ' || ?1 || '%' ESCAPE '\' OR lower(name) LIKE '%.' || ?1 || '%' ESCAPE '\')
		GROUP BY lower(email), name`, like)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	// One row a name an address came with: the address's own, with the name it came with last.
	byEmail := map[string]*Person{}
	for rows.Next() {
		var p Person
		if err := rows.Scan(&p.Name, &p.Email, &p.score, &p.last); err != nil {
			return nil, err
		}
		if p.Name != "" {
			p.nameAt = p.last
		}
		key := strings.ToLower(p.Email)
		was, ok := byEmail[key]
		if !ok {
			byEmail[key] = &p
			continue
		}
		was.score += p.score
		was.last = max(was.last, p.last)
		if p.Name != "" && p.nameAt > was.nameAt {
			was.Name, was.nameAt = p.Name, p.nameAt
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	found := make([]Person, 0, len(byEmail))
	for _, p := range byEmail {
		found = append(found, *p)
	}
	slices.SortFunc(found, func(a, b Person) int {
		switch {
		case a.score != b.score:
			return b.score - a.score
		case a.last != b.last:
			if a.last > b.last {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Email, b.Email)
	})
	return found[:min(limit, len(found))], nil
}

// WritesTo is the domains of the addresses the account has written to, in lower case: whom
// the user knows, for telling a look-alike from the real one.
func (s *Store) WritesTo(ctx context.Context) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT DISTINCT lower(substr(email, instr(email, '@') + 1)) FROM (
			SELECT json_extract(r.value, '$.email') AS email
			FROM messages m, json_each(m.recipients) r
			WHERE EXISTS (SELECT 1 FROM message_labels WHERE message = m.message AND label = 'SENT')
		) WHERE instr(email, '@') > 0`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	domains := []string{}
	for rows.Next() {
		var d string
		if err := rows.Scan(&d); err != nil {
			return nil, err
		}
		domains = append(domains, d)
	}
	return domains, rows.Err()
}
