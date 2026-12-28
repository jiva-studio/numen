package searchquery

// The messages of the problems of stages.
const (
	messageStages        = "searchQuery.tooManyStages"
	messageTop           = "searchQuery.topCount"
	messageSortKey       = "searchQuery.sortKey"
	messageSortDirection = "searchQuery.sortDirection"
	messageRerankForm    = "searchQuery.rerankUse"
	messageRerankWindow  = "searchQuery.rerankWindow"
	messageRerankQuery   = "searchQuery.rerankQuery"
	messageUnknownStage  = "searchQuery.unknownStage"
)

func (n *normalizer) convertStages(raw []RawStage, defaultQuery string) []Stage {
	stages := make([]Stage, 0, len(raw))
	for i, one := range raw {
		if i == MaxStages {
			n.addProblem(one.Position, messageStages, getCountParams(MaxStages))
			break
		}
		stage, isValid := n.convertStage(one, defaultQuery)
		if isValid {
			stages = append(stages, stage)
		}
	}
	return stages
}

func (n *normalizer) convertStage(raw RawStage, defaultQuery string) (Stage, bool) {
	switch raw.Name {
	case StageNameRerank:
		rerank, isValid := n.convertRerank(raw, defaultQuery)
		return Stage{Kind: StageRerank, Rerank: rerank, Position: raw.Position}, isValid
	case StageNameTop:
		count, isValid := n.convertTop(raw)
		return Stage{Kind: StageTop, Count: count, Position: raw.Position}, isValid
	case StageNameSortBy:
		sort, isValid := n.convertSortBy(raw)
		return Stage{Kind: StageSortBy, Sort: sort, Position: raw.Position}, isValid
	}
	n.addProblem(raw.Position, messageUnknownStage, map[string]string{"name": raw.Name})
	return Stage{}, false
}

func (n *normalizer) convertTop(raw RawStage) (int, bool) {
	params := getCountParams(n.limits.MaxLimit)
	if len(raw.Args) != 1 {
		n.addProblem(raw.Position, messageTop, params)
		return 0, false
	}
	arg := raw.Args[0]
	if !arg.IsInt || arg.Number < 1 || arg.Number > int64(n.limits.MaxLimit) {
		n.addProblem(arg.Position, messageTop, params)
		return 0, false
	}
	return int(arg.Number), true
}

func (n *normalizer) convertSortBy(raw RawStage) (SortStage, bool) {
	if len(raw.Args) < 1 || len(raw.Args) > 2 {
		n.addProblem(raw.Position, messageSortKey, nil)
		return SortStage{}, false
	}
	keyArg := raw.Args[0]
	key, isKey := ParseSortKey(keyArg.Text)
	if keyArg.IsInt || !isKey {
		suggestion, _ := suggestFrom(keyArg.Text, listSortKeys())
		n.problems = append(n.problems, Problem{Position: keyArg.Position, Message: messageSortKey, Suggestion: suggestion})
		return SortStage{}, false
	}
	stage := SortStage{Key: key, IsDescending: key.IsDescendingByDefault()}
	if len(raw.Args) == 1 {
		return stage, true
	}
	directionArg := raw.Args[1]
	isDescending, isDirection := ParseSortDirection(directionArg.Text)
	if directionArg.IsInt || !isDirection {
		n.addProblem(directionArg.Position, messageSortDirection, nil)
		return SortStage{}, false
	}
	stage.IsDescending = isDescending
	return stage, true
}

func (n *normalizer) convertRerank(raw RawStage, defaultQuery string) (RerankStage, bool) {
	texts, window, isValid := n.splitRerankArgs(raw)
	if !isValid {
		return RerankStage{}, false
	}
	stage := RerankStage{Query: defaultQuery, Window: window}
	if len(texts) > 0 && texts[0] != "" {
		stage.Query = texts[0]
	}
	if len(texts) > 1 {
		stage.Instruction = texts[1]
	}
	if stage.Query == "" {
		n.addProblem(raw.Position, messageRerankQuery, nil)
		return RerankStage{}, false
	}
	return stage, true
}

func (n *normalizer) splitRerankArgs(raw RawStage) ([]string, int, bool) {
	args, window := raw.Args, 0
	if last := len(args) - 1; last >= 0 && args[last].IsInt {
		if args[last].Number < 1 || args[last].Number > MaxRerankWindow {
			n.addProblem(args[last].Position, messageRerankWindow, getCountParams(MaxRerankWindow))
			return nil, 0, false
		}
		window, args = int(args[last].Number), args[:last]
	}
	if len(args) > 2 {
		n.addProblem(raw.Position, messageRerankForm, nil)
		return nil, 0, false
	}
	texts := make([]string, len(args))
	for i, arg := range args {
		if arg.IsInt {
			n.addProblem(arg.Position, messageRerankForm, nil)
			return nil, 0, false
		}
		texts[i] = arg.Text
	}
	return texts, window, true
}
