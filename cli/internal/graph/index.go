package graph

import "context"

// rebuildIndex recomputes every global score from the parsed graph
// (spec section 5: scores stay cheap relative to parsing, so a full
// rebuild runs after every build phase): FTS5 + trigram seeds, weighted
// PageRank + god-nodes, Louvain communities, entry-point processes.
func (d *DB) rebuildIndex(ctx context.Context) error {
	if err := d.rebuildSearchIndex(ctx); err != nil {
		return err
	}
	if err := d.computePageRank(ctx); err != nil {
		return err
	}
	if err := d.detectCommunities(ctx); err != nil {
		return err
	}
	if err := d.computeLayout(ctx); err != nil {
		return err
	}
	if err := d.extractProcesses(ctx); err != nil {
		return err
	}
	return nil
}
