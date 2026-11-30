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

var quickReachKinds = map[string]bool{
	"binary": true, "file": true, "image": true, "dir": true, "url": true, "command": true, "stack": true,
}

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
	ID string `json:"id"`
	qrItemFields
}

func registerQuickReach(r *Registry) {
	r.Register(Op{
		Namespace: "quickreach", Name: "listGroups", Signature: "listGroups(): Group[]",
		Doc: "list Quick Reach groups", Risk: RiskRead,
		Run: func(ctx context.Context, args json.RawMessage) (any, *OpCall, error) {
			store, err := quickreach.Open(ctx)
			if err != nil {
				return nil, nil, err
			}
			defer store.Close()
			groups, err := store.ListGroups(ctx)
			return groups, nil, err
		},
	})

	r.Register(Op{
		Namespace: "quickreach", Name: "listItems", Signature: "listItems(args?: {group?: string}): Item[]",
		Doc: "list Quick Reach items, optionally in one group (id or name)", Risk: RiskRead,
		Run: func(ctx context.Context, args json.RawMessage) (any, *OpCall, error) {
			var a struct {
				Group string `json:"group"`
			}
			if err := decodeArgs(args, &a); err != nil {
				return nil, nil, err
			}
			store, err := quickreach.Open(ctx)
			if err != nil {
				return nil, nil, err
			}
			defer store.Close()
			items, err := store.ListItems(ctx)
			if err != nil {
				return nil, nil, err
			}
			if strings.TrimSpace(a.Group) == "" {
				return items, nil, nil
			}
			groups, err := store.ListGroups(ctx)
			if err != nil {
				return nil, nil, err
			}
			g, ok := findGroup(groups, a.Group)
			if !ok {
				return nil, nil, fmt.Errorf("unknown group %q", a.Group)
			}
			out := []quickreach.Item{}
			for _, it := range items {
				if it.GroupID == g.ID {
					out = append(out, it)
				}
			}
			return out, nil, nil
		},
	})

	r.Register(Op{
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
			store, err := quickreach.Open(ctx)
			if err != nil {
				return nil, nil, err
			}
			defer store.Close()
			g, err := store.UpsertGroup(ctx, quickreach.Group{Name: a.Name, Icon: a.Icon, Color: a.Color})
			if err != nil {
				return nil, nil, err
			}
			undo := mustOpCall("quickreach.removeGroup", map[string]string{"id": g.ID})
			return g, undo, nil
		},
	})

	r.Register(Op{
		Namespace: "quickreach", Name: "addItem",
		Signature: "addItem(args: {target: string; label?: string; kind?: \"binary\"|\"file\"|\"image\"|\"dir\"|\"url\"|\"command\"; args?: string; working_dir?: string; group?: string; icon?: string}): Item",
		Doc:       "add a shortcut; kind is inferred from target when omitted; unknown group names are created",
		Risk:      RiskAdditive,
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
			kind := a.Kind
			if kind == "" {
				kind = inferItemKind(a.Target)
			}
			label := strings.TrimSpace(a.Label)
			if label == "" {
				label = defaultItemLabel(kind, a.Target)
			}
			store, err := quickreach.Open(ctx)
			if err != nil {
				return nil, nil, err
			}
			defer store.Close()
			it := quickreach.Item{
				Label: label, Kind: kind, Target: a.Target, Args: a.Args,
				WorkingDir: a.WorkingDir, Icon: a.Icon,
			}
			if strings.TrimSpace(a.Group) != "" {
				gid, err := groupIDByKey(ctx, store, a.Group)
				if err != nil {
					return nil, nil, err
				}
				it.GroupID = gid
			}
			saved, err := store.UpsertItem(ctx, it)
			if err != nil {
				return nil, nil, err
			}
			undo := mustOpCall("quickreach.removeItem", map[string]string{"id": saved.ID})
			return saved, undo, nil
		},
	})

	r.Register(Op{
		Namespace: "quickreach", Name: "updateItem",
		Signature: "updateItem(args: {id: string; label?: string; kind?: string; target?: string; args?: string; working_dir?: string; group?: string; icon?: string}): Item",
		Doc:       "change fields of a Quick Reach item; group \"\" removes it from its group",
		Risk:      RiskChange,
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
			store, err := quickreach.Open(ctx)
			if err != nil {
				return nil, nil, err
			}
			defer store.Close()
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
					gid, err := groupIDByKey(ctx, store, *a.Group)
					if err != nil {
						return nil, nil, err
					}
					it.GroupID = gid
				}
			}
			saved, err := store.UpsertItem(ctx, it)
			if err != nil {
				return nil, nil, err
			}
			undo := mustOpCall("quickreach.updateItem", updateItemArgs{
				ID: prev.ID,
				qrItemFields: qrItemFields{
					Label: &prev.Label, Kind: &prev.Kind, Target: &prev.Target, Args: &prev.Args,
					WorkingDir: &prev.WorkingDir, Group: &prev.GroupID, Icon: &prev.Icon,
				},
			})
			return saved, undo, nil
		},
	})

	r.Register(Op{
		Namespace: "quickreach", Name: "removeItem", Signature: "removeItem(args: {id: string}): void",
		Doc: "remove a Quick Reach item (staged for review)", Risk: RiskDestructive,
		Summarize: func(raw json.RawMessage) string {
			var a struct {
				ID string `json:"id"`
			}
			if decodeArgs(raw, &a) != nil {
				return "Quick Reach › remove item"
			}
			return "Quick Reach › remove item " + itemDisplay(a.ID)
		},
		Run: func(ctx context.Context, args json.RawMessage) (any, *OpCall, error) {
			var a struct {
				ID string `json:"id"`
			}
			if err := decodeArgs(args, &a); err != nil {
				return nil, nil, err
			}
			if strings.TrimSpace(a.ID) == "" {
				return nil, nil, errors.New("id is required")
			}
			store, err := quickreach.Open(ctx)
			if err != nil {
				return nil, nil, err
			}
			defer store.Close()
			return nil, nil, store.DeleteItem(ctx, a.ID)
		},
	})

	r.Register(Op{
		Namespace: "quickreach", Name: "removeGroup", Signature: "removeGroup(args: {id: string}): void",
		Doc: "remove a Quick Reach group; its items become ungrouped (staged for review)", Risk: RiskDestructive,
		Summarize: func(raw json.RawMessage) string {
			var a struct {
				ID string `json:"id"`
			}
			if decodeArgs(raw, &a) != nil {
				return "Quick Reach › remove group"
			}
			return "Quick Reach › remove group " + groupDisplay(a.ID)
		},
		Run: func(ctx context.Context, args json.RawMessage) (any, *OpCall, error) {
			var a struct {
				ID string `json:"id"`
			}
			if err := decodeArgs(args, &a); err != nil {
				return nil, nil, err
			}
			if strings.TrimSpace(a.ID) == "" {
				return nil, nil, errors.New("id is required")
			}
			store, err := quickreach.Open(ctx)
			if err != nil {
				return nil, nil, err
			}
			defer store.Close()
			return nil, nil, store.DeleteGroup(ctx, a.ID)
		},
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
	defer store.Close()
	it, err := store.GetItem(context.Background(), id)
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
	defer store.Close()
	groups, err := store.ListGroups(context.Background())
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

// mustOpCall builds an undo call. The arguments are plain values, so
// marshalling cannot fail.
func mustOpCall(op string, args any) *OpCall {
	b, err := json.Marshal(args)
	if err != nil {
		panic(err)
	}
	return &OpCall{Op: op, Args: b}
}
