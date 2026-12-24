package searchwire

import (
	"errors"
	"slices"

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
	var scope Scope
	for _, name := range names {
		kind := domain.SourceKind(name)
		switch kind {
		case domain.KindNote, domain.KindFile, domain.KindPlugin:
			scope.Kinds = append(scope.Kinds, kind)
		default:
			return Scope{}, invalidScope()
		}
	}
	if !slices.Contains(scope.Kinds, domain.KindPlugin) {
		if filter != nil || group != "" {
			return Scope{}, invalidScope()
		}
		return scope, nil
	}
	if filter == nil && group == "" {
		return scope, nil
	}
	if group == "" {
		group = filter.GetOnlySourceId()
	}
	if filter.GetExcludeSourceId() != "" && group != "" {
		return Scope{}, invalidScope()
	}
	prefix, err := source.BuildPluginPrefix(filter.GetPluginId(), filter.GetCollection(), group)
	if err != nil {
		return Scope{}, invalidScope()
	}
	scope.Prefix = prefix + "/"
	if excluded := filter.GetExcludeSourceId(); excluded != "" {
		prefix, err = source.BuildPluginPrefix(filter.GetPluginId(), filter.GetCollection(), excluded)
		if err != nil {
			return Scope{}, invalidScope()
		}
		scope.ExcludePrefix = prefix + "/"
	}
	return scope, nil
}

func invalidScope() error {
	return connect.NewError(connect.CodeInvalidArgument, errors.New("invalid source scope"))
}

func WriteTarget(path, author string) *v1.PluginSearchTarget {
	key, ok := source.ParsePluginPath(path)
	if !ok {
		return nil
	}
	return &v1.PluginSearchTarget{PluginId: key.Owner, Collection: key.Collection, GroupId: key.GroupID, SourceId: key.SourceID, Author: author}
}
