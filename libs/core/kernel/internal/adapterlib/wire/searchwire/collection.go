// Package searchwire translates source filters and search destinations at the RPC boundary.
package searchwire

import (
	"errors"
	"slices"
	"time"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/source"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

type Scope struct {
	Kinds         []domain.SourceKind
	Prefix        string
	ExcludePrefix string
}

func ReadScope(names []string, filter *v1.CollectionFilter, group string) (Scope, error) {
	kinds, err := readKinds(names)
	if err != nil {
		return Scope{}, err
	}
	scope := Scope{Kinds: kinds}
	if filter == nil && group == "" {
		return scope, nil
	}
	if !slices.Contains(scope.Kinds, domain.KindPlugin) {
		return Scope{}, getInvalidScopeError()
	}
	return readPluginScope(scope, filter, group)
}

func readPluginScope(scope Scope, filter *v1.CollectionFilter, group string) (Scope, error) {
	only := filter.GetOnlySourceId()
	if group != "" && only != "" && group != only {
		return Scope{}, getInvalidScopeError()
	}
	if group == "" {
		group = only
	}
	if filter.GetExcludeSourceId() != "" && group != "" {
		return Scope{}, getInvalidScopeError()
	}
	prefix, err := source.BuildPluginPrefix(filter.GetPluginId(), filter.GetCollection(), group)
	if err != nil {
		return Scope{}, getInvalidScopeError()
	}
	scope.Prefix = prefix + "/"
	if excluded := filter.GetExcludeSourceId(); excluded != "" {
		prefix, err = source.BuildPluginPrefix(filter.GetPluginId(), filter.GetCollection(), excluded)
		if err != nil {
			return Scope{}, getInvalidScopeError()
		}
		scope.ExcludePrefix = prefix + "/"
	}
	return scope, nil
}

func readKinds(names []string) ([]domain.SourceKind, error) {
	kinds := make([]domain.SourceKind, 0, len(names))
	for _, name := range names {
		switch kind := domain.SourceKind(name); kind {
		case domain.KindNote, domain.KindFile, domain.KindPlugin:
			kinds = append(kinds, kind)
		default:
			return nil, getInvalidScopeError()
		}
	}
	return kinds, nil
}

func getInvalidScopeError() error {
	return connect.NewError(connect.CodeInvalidArgument, errors.New("invalid source scope"))
}

func WriteTarget(path, author string, at time.Time) *v1.PluginSearchTarget {
	key, ok := source.ParsePluginPath(path)
	if !ok {
		return nil
	}
	target := &v1.PluginSearchTarget{PluginId: key.Owner, Collection: key.Collection, GroupId: key.GroupID, SourceId: key.SourceID, Author: author}
	if !at.IsZero() {
		target.At = at.Format(time.RFC3339Nano)
	}
	return target
}
