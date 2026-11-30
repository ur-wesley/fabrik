package homeapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ur-wesley/fabrik/cli/quickreach"
)

//nolint:gochecknoglobals // lookup tables are intentionally package-level and read-only after init.
var quickReachKinds = map[string]bool{
	"binary": true, "file": true, "image": true, "dir": true, "url": true, "command": true, "stack": true,
}

//nolint:gochecknoglobals // lookup tables are intentionally package-level and read-only after init.
var executableExts = map[string]bool{".exe": true, ".lnk": true, ".app": true, ".bat": true, ".cmd": true}

type addGroupArgs struct {
	Name  string `json:"name"`
	Icon  string `json:"icon"`
	Color string `json:"color"`
}

type addItemArgs struct {
	Target     string `json:"target"`
	Label      string `json:"label"`
	Kind       string `json:"kind"`
	Args       string `json:"args"`
	WorkingDir string `json:"working_dir"`
	Group      string `json:"group"`
	Icon       string `json:"icon"`
}

// qrItemFields holds the optional, updatable item fields. A nil pointer
// means "leave unchanged".
type qrItemFields struct {
	Label      *string `json:"label"`
	Kind       *string `json:"kind"`
	Target     *string `json:"target"`
	Args       *string `json:"args"`
	WorkingDir *string `json:"working_dir"`
	Group      *string `json:"group"`
	Icon       *string `json:"icon"`
}

type updateItemArgs struct {
	qrItemFields
	ID string `json:"id"`
}

// withQuickReachStore opens the store, runs fn, and closes it, folding a
// close failure into the returned error when fn succeeded.
func withQuickReachStore(
	ctx context.Context,
	fn func(ctx context.Context, store *quickreach.Store) (any, *OpCall, error),
) (result any, undo *OpCall, err error) {
	store, err := quickreach.Open(ctx)
	if err != nil {
		return nil, nil, err
	}
	defer func() {
		if cerr := store.Close(); cerr != nil && err == nil {
			err = cerr
		}
	}()
	return fn(ctx, store)
}

func registerQuickReach(r *Registry) {
	r.Register(listGroupsOp())
	r.Register(listItemsOp())
	r.Register(addGroupOp())
	r.Register(addItemOp())
	r.Register(updateItemOp())
	r.Register(removeItemOp())
	r.Register(removeGroupOp())
}

func listGroupsOp() Op {
	return Op{
		Namespace: "quickreach", Name: "listGroups", Signature: "listGroups(): Group[]",
		Doc: "list Quick Reach groups", Risk: RiskRead,
		Run: func(ctx context.Context, args json.RawMessage) (any, *OpCall, error) {
			return withQuickReachStore(ctx, func(ctx context.Context, store *quickreach.Store) (any, *OpCall, error) {
				groups, err := store.ListGroups(ctx)
				return groups, nil, err
			})
		},
	}
}

func listItemsOp() Op {
	return Op{
		Namespace: "quickreach", Name: "listItems", Signature: "listItems(args?: {group?: string}): Item[]",
		Doc: "list Quick Reach items, optionally in one group (id or name)", Risk: RiskRead,
		Run: func(ctx context.Context, args json.RawMessage) (any, *OpCall, error) {
			var a struct {
				Group string `json:"group"`
			}
			if err := decodeArgs(args, &a); err != nil {
				return nil, nil, err
			}
			return runListItems(ctx, a.Group)
		},
	}
}

func addGroupOp() Op {
	return Op{
		Namespace: "quickreach", Name: "addGroup",
		Signature: "addGroup(args: {name: string; icon?: string; color?: string}): Group",
		Doc:       "create a Quick Reach group", Risk: RiskAdditive,
		Summarize: func(raw json.RawMessage) string {
			var a addGroupArgs
			if decodeArgs(raw, &a) != nil {
				return "Quick Reach › add group"
			}
			return fmt.Sprintf("Quick Reach › add group %q", a.Name)
		},
		Run: func(ctx context.Context, args json.RawMessage) (any, *OpCall, error) {
			var a addGroupArgs
			if err := decodeArgs(args, &a); err != nil {
				return nil, nil, err
			}
			return withQuickReachStore(ctx, func(ctx context.Context, store *quickreach.Store) (any, *OpCall, error) {
				g, err := store.UpsertGroup(ctx, quickreach.Group{Name: a.Name, Icon: a.Icon, Color: a.Color})
				if err != nil {
					return nil, nil, err
				}
				undo, err := newOpCall("quickreach.removeGroup", map[string]string{"id": g.ID})
				if err != nil {
					return nil, nil, err
				}
				return g, undo, nil
			})
		},
	}
}

func addItemOp() Op {
	return Op{
		Namespace: "quickreach", Name: "addItem",
		Signature: "addItem(args: {target: string; label?: string; kind?: \"binary\"|\"file\"|\"image\"|" +
			"\"dir\"|\"url\"|\"command\"; args?: string; working_dir?: string; group?: string; icon?: string}): Item",
		Doc:  "add a shortcut; kind is inferred from target when omitted; unknown group names are created",
		Risk: RiskAdditive,
		Validate: func(raw json.RawMessage) error {
			var a addItemArgs
			if err := decodeArgs(raw, &a); err != nil {
				return err
			}
			if strings.TrimSpace(a.Target) == "" {
				return errors.New("target is required")
			}
			return checkKind(a.Kind)
		},
		Summarize: summarizeAddItem,
		Run: func(ctx context.Context, args json.RawMessage) (any, *OpCall, error) {
			var a addItemArgs
			if err := decodeArgs(args, &a); err != nil {
				return nil, nil, err
			}
			if strings.TrimSpace(a.Target) == "" {
				return nil, nil, errors.New("target is required")
			}
			if err := checkKind(a.Kind); err != nil {
				return nil, nil, err
			}
			return runAddItem(ctx, a)
		},
	}
}

func updateItemOp() Op {
	return Op{
		Namespace: "quickreach", Name: "updateItem",
		Signature: "updateItem(args: {id: string; label?: string; kind?: string; target?: string; " +
			"args?: string; working_dir?: string; group?: string; icon?: string}): Item",
		Doc:  "change fields of a Quick Reach item; group \"\" removes it from its group",
		Risk: RiskChange,
		Validate: func(raw json.RawMessage) error {
			var a updateItemArgs
			if err := decodeArgs(raw, &a); err != nil {
				return err
			}
			if strings.TrimSpace(a.ID) == "" {
				return errors.New("id is required")
			}
			if a.Kind != nil {
				return checkKind(*a.Kind)
			}
			return nil
		},
		Summarize: func(raw json.RawMessage) string {
			var a updateItemArgs
			if decodeArgs(raw, &a) != nil {
				return "Quick Reach › update item"
			}
			return "Quick Reach › update item " + itemDisplay(a.ID)
		},
		Run: func(ctx context.Context, args json.RawMessage) (any, *OpCall, error) {
			var a updateItemArgs
			if err := decodeArgs(args, &a); err != nil {
				return nil, nil, err
			}
			if strings.TrimSpace(a.ID) == "" {
				return nil, nil, errors.New("id is required")
			}
			if a.Kind != nil {
				if err := checkKind(*a.Kind); err != nil {
					return nil, nil, err
				}
			}
			return runUpdateItem(ctx, a)
		},
	}
}

func removeItemOp() Op {
	return Op{
		Namespace: "quickreach", Name: "removeItem", Signature: "removeItem(args: {id: string}): void",
		Doc: "remove a Quick Reach item (staged for review)", Risk: RiskDestructive,
		Summarize: summarizeRemove("Quick Reach › remove item", itemDisplay),
		Run: func(ctx context.Context, args json.RawMessage) (any, *OpCall, error) {
			return runRemoveByID(ctx, args, func(ctx context.Context, store *quickreach.Store, id string) error {
				return store.DeleteItem(ctx, id)
			})
		},
	}
}

func removeGroupOp() Op {
	return Op{
		Namespace: "quickreach", Name: "removeGroup", Signature: "removeGroup(args: {id: string}): void",
		Doc: "remove a Quick Reach group; its items become ungrouped (staged for review)", Risk: RiskDestructive,
		Summarize: summarizeRemove("Quick Reach › remove group", groupDisplay),
		Run: func(ctx context.Context, args json.RawMessage) (any, *OpCall, error) {
			return runRemoveByID(ctx, args, func(ctx context.Context, store *quickreach.Store, id string) error {
				return store.DeleteGroup(ctx, id)
			})
		},
	}
}

// removeIDArgs is the shared {id} argument of the remove ops.
type removeIDArgs struct {
	ID string `json:"id"`
}

// summarizeRemove builds the Summarize closure for a remove op.
func summarizeRemove(label string, display func(string) string) func(json.RawMessage) string {
	return func(raw json.RawMessage) string {
		var a removeIDArgs
		if decodeArgs(raw, &a) != nil {
			return label
		}
		return label + " " + display(a.ID)
	}
}

// runRemoveByID decodes an {id} argument, validates it, and deletes via del.
func runRemoveByID(
	ctx context.Context,
	args json.RawMessage,
	del func(ctx context.Context, store *quickreach.Store, id string) error,
) (any, *OpCall, error) {
	return withQuickReachStore(ctx, func(ctx context.Context, store *quickreach.Store) (any, *OpCall, error) {
		var a removeIDArgs
		if err := decodeArgs(args, &a); err != nil {
			return nil, nil, err
		}
		if strings.TrimSpace(a.ID) == "" {
			return nil, nil, errors.New("id is required")
		}
		return nil, nil, del(ctx, store, a.ID)
	})
}

// runListItems lists items, optionally filtered to one group (id or name).
func runListItems(ctx context.Context, group string) (any, *OpCall, error) {
	return withQuickReachStore(ctx, func(ctx context.Context, store *quickreach.Store) (any, *OpCall, error) {
		items, err := store.ListItems(ctx)
		if err != nil {
			return nil, nil, err
		}
		if strings.TrimSpace(group) == "" {
			return items, nil, nil
		}
		groups, err := store.ListGroups(ctx)
		if err != nil {
			return nil, nil, err
		}
		g, ok := findGroup(groups, group)
		if !ok {
			return nil, nil, fmt.Errorf("unknown group %q", group)
		}
		out := []quickreach.Item{}
		for _, it := range items {
			if it.GroupID == g.ID {
				out = append(out, it)
			}
		}
		return out, nil, nil
	})
}

// runAddItem validates a and stores the new item, resolving its group,
// kind, and label defaults.
func runAddItem(ctx context.Context, a addItemArgs) (any, *OpCall, error) {
	return withQuickReachStore(ctx, func(ctx context.Context, store *quickreach.Store) (any, *OpCall, error) {
		kind := a.Kind
		if kind == "" {
			kind = inferItemKind(a.Target)
		}
		label := strings.TrimSpace(a.Label)
		if label == "" {
			label = defaultItemLabel(kind, a.Target)
		}
		it := quickreach.Item{
			Label: label, Kind: kind, Target: a.Target, Args: a.Args,
			WorkingDir: a.WorkingDir, Icon: a.Icon,
		}
		if strings.TrimSpace(a.Group) != "" {
			groupID, err := groupIDByKey(ctx, store, a.Group)
			if err != nil {
				return nil, nil, err
			}
			it.GroupID = groupID
		}
		saved, err := store.UpsertItem(ctx, it)
		if err != nil {
			return nil, nil, err
		}
		undo, err := newOpCall("quickreach.removeItem", map[string]string{"id": saved.ID})
		if err != nil {
			return nil, nil, err
		}
		return saved, undo, nil
	})
}

// runUpdateItem applies the set fields of a to the stored item and records
// an undo call restoring the previous values.
func runUpdateItem(ctx context.Context, a updateItemArgs) (any, *OpCall, error) {
	return withQuickReachStore(ctx, func(ctx context.Context, store *quickreach.Store) (any, *OpCall, error) {
		cur, err := store.GetItem(ctx, a.ID)
		if err != nil {
			return nil, nil, fmt.Errorf("quick reach item %q: %w", a.ID, err)
		}
		prev := *cur
		it := *cur
		setString(&it.Label, a.Label)
		setString(&it.Kind, a.Kind)
		setString(&it.Target, a.Target)
		setString(&it.Args, a.Args)
		setString(&it.WorkingDir, a.WorkingDir)
		setString(&it.Icon, a.Icon)
		if a.Group != nil {
			if *a.Group == "" {
				it.GroupID = ""
			} else {
				var groupID string
				groupID, err = groupIDByKey(ctx, store, *a.Group)
				if err != nil {
					return nil, nil, err
				}
				it.GroupID = groupID
			}
		}
		saved, err := store.UpsertItem(ctx, it)
		if err != nil {
			return nil, nil, err
		}
		undo, err := newOpCall("quickreach.updateItem", updateItemArgs{
			ID: prev.ID,
			qrItemFields: qrItemFields{
				Label: &prev.Label, Kind: &prev.Kind, Target: &prev.Target, Args: &prev.Args,
				WorkingDir: &prev.WorkingDir, Group: &prev.GroupID, Icon: &prev.Icon,
			},
		})
		if err != nil {
			return nil, nil, err
		}
		return saved, undo, nil
	})
}

// checkKind rejects an item kind outside the known set. Empty means infer.
func checkKind(kind string) error {
	if kind != "" && !quickReachKinds[kind] {
		return fmt.Errorf("unknown item kind %q", kind)
	}
	return nil
}

// inferItemKind picks an item kind from its target: http(s) URLs are "url",
// existing directories "dir", existing executables "binary", other existing
// files "file", and anything else a "command".
func inferItemKind(target string) string {
	lower := strings.ToLower(target)
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
		return "url"
	}
	info, err := os.Stat(target)
	if err != nil {
		return "command"
	}
	if info.IsDir() {
		return "dir"
	}
	if executableExts[strings.ToLower(filepath.Ext(target))] {
		return "binary"
	}
	return "file"
}

// defaultItemLabel is the label used when the caller gives none: the URL
// without its scheme, the file or folder name without extension, or the
// command text.
func defaultItemLabel(kind, target string) string {
	var label string
	switch kind {
	case "url":
		label = urlDisplay(target)
	case "command":
		label = target
	default:
		base := filepath.Base(target)
		label = strings.TrimSuffix(base, filepath.Ext(base))
	}
	if strings.TrimSpace(label) == "" {
		return target
	}
	return label
}

func urlDisplay(target string) string {
	s := target
	for _, p := range []string{"https://", "http://"} {
		if len(s) >= len(p) && strings.EqualFold(s[:len(p)], p) {
			s = s[len(p):]
			break
		}
	}
	return strings.TrimSuffix(s, "/")
}

// findGroup matches a group by id, or by case-insensitive name.
func findGroup(groups []quickreach.Group, key string) (quickreach.Group, bool) {
	k := strings.TrimSpace(key)
	for _, g := range groups {
		if g.ID == k || strings.EqualFold(g.Name, k) {
			return g, true
		}
	}
	return quickreach.Group{}, false
}

// groupIDByKey returns the id of the group matching key (id or name). When
// nothing matches, a new group named key is created.
func groupIDByKey(ctx context.Context, store *quickreach.Store, key string) (string, error) {
	groups, err := store.ListGroups(ctx)
	if err != nil {
		return "", err
	}
	if g, ok := findGroup(groups, key); ok {
		return g.ID, nil
	}
	g, err := store.UpsertGroup(ctx, quickreach.Group{Name: strings.TrimSpace(key)})
	if err != nil {
		return "", err
	}
	return g.ID, nil
}

func setString(dst *string, src *string) {
	if src != nil {
		*dst = *src
	}
}

// itemDisplay names an item by its label, falling back to its id.
func itemDisplay(id string) string {
	store, err := quickreach.Open(context.Background())
	if err != nil {
		return id
	}
	it, err := store.GetItem(context.Background(), id)
	if cerr := store.Close(); cerr != nil && err == nil {
		err = cerr
	}
	if err != nil || strings.TrimSpace(it.Label) == "" {
		return id
	}
	return fmt.Sprintf("%q", it.Label)
}

// groupDisplay names a group by its name, falling back to its id.
func groupDisplay(id string) string {
	store, err := quickreach.Open(context.Background())
	if err != nil {
		return id
	}
	groups, err := store.ListGroups(context.Background())
	if cerr := store.Close(); cerr != nil && err == nil {
		err = cerr
	}
	if err != nil {
		return id
	}
	if g, ok := findGroup(groups, id); ok {
		return fmt.Sprintf("%q", g.Name)
	}
	return id
}

// summarizeAddItem reads as "Quick Reach › Group › add \"label\"".
func summarizeAddItem(raw json.RawMessage) string {
	var a addItemArgs
	if decodeArgs(raw, &a) != nil {
		return "Quick Reach › add item"
	}
	kind := a.Kind
	if kind == "" {
		kind = inferItemKind(a.Target)
	}
	display := strings.TrimSpace(a.Label)
	if display == "" {
		display = defaultItemLabel(kind, a.Target)
	}
	prefix := "Quick Reach"
	if g := strings.TrimSpace(a.Group); g != "" {
		prefix += " › " + g
	}
	return fmt.Sprintf("%s › add %q", prefix, display)
}

// newOpCall builds an undo call. The arguments are plain values, so
// marshalling them cannot fail in practice; the error return keeps the
// failure mode explicit instead of panicking.
func newOpCall(op string, args any) (*OpCall, error) {
	b, err := json.Marshal(args)
	if err != nil {
		return nil, err
	}
	return &OpCall{Op: op, Args: b}, nil
}
