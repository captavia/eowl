package eowl

// Run0 executes a zero-extractor native handler using eng and ctx.
func Run0[C any, Res any](
	eng *Engine,
	ctx Context,
	native C,
	h func(C) (Res, error),
) error {
	eng = resolveEngine(eng)
	res, err := h(native)
	if err != nil {
		return eng.handleError(ctx, err)
	}
	return eng.handleOK(ctx, res)
}

// Run1 extracts 1 typed parameter and executes the native handler.
func Run1[C any, T1 any, PT1 ExtractorPtr[T1], Res any](
	eng *Engine,
	ctx Context,
	native C,
	h func(C, PT1) (Res, error),
) error {
	eng = resolveEngine(eng)
	t1 := new(T1)
	if err := PT1(t1).Extract(ctx, eng); err != nil {
		return eng.handleExtractError(ctx, err)
	}
	res, err := h(native, t1)
	if err != nil {
		return eng.handleError(ctx, err)
	}
	return eng.handleOK(ctx, res)
}

// Run2 extracts 2 typed parameters sequentially and executes the native handler.
func Run2[C any, T1, T2 any, PT1 ExtractorPtr[T1], PT2 ExtractorPtr[T2], Res any](
	eng *Engine,
	ctx Context,
	native C,
	h func(C, PT1, PT2) (Res, error),
) error {
	eng = resolveEngine(eng)
	t1 := new(T1)
	if err := PT1(t1).Extract(ctx, eng); err != nil {
		return eng.handleExtractError(ctx, err)
	}
	t2 := new(T2)
	if err := PT2(t2).Extract(ctx, eng); err != nil {
		return eng.handleExtractError(ctx, err)
	}
	res, err := h(native, t1, t2)
	if err != nil {
		return eng.handleError(ctx, err)
	}
	return eng.handleOK(ctx, res)
}

// Run3 extracts 3 typed parameters sequentially and executes the native handler.
func Run3[C any, T1, T2, T3 any, PT1 ExtractorPtr[T1], PT2 ExtractorPtr[T2], PT3 ExtractorPtr[T3], Res any](
	eng *Engine,
	ctx Context,
	native C,
	h func(C, PT1, PT2, PT3) (Res, error),
) error {
	eng = resolveEngine(eng)
	t1 := new(T1)
	if err := PT1(t1).Extract(ctx, eng); err != nil {
		return eng.handleExtractError(ctx, err)
	}
	t2 := new(T2)
	if err := PT2(t2).Extract(ctx, eng); err != nil {
		return eng.handleExtractError(ctx, err)
	}
	t3 := new(T3)
	if err := PT3(t3).Extract(ctx, eng); err != nil {
		return eng.handleExtractError(ctx, err)
	}
	res, err := h(native, t1, t2, t3)
	if err != nil {
		return eng.handleError(ctx, err)
	}
	return eng.handleOK(ctx, res)
}

// Run4 extracts 4 typed parameters sequentially and executes the native handler.
func Run4[C any, T1, T2, T3, T4 any, PT1 ExtractorPtr[T1], PT2 ExtractorPtr[T2], PT3 ExtractorPtr[T3], PT4 ExtractorPtr[T4], Res any](
	eng *Engine,
	ctx Context,
	native C,
	h func(C, PT1, PT2, PT3, PT4) (Res, error),
) error {
	eng = resolveEngine(eng)
	t1 := new(T1)
	if err := PT1(t1).Extract(ctx, eng); err != nil {
		return eng.handleExtractError(ctx, err)
	}
	t2 := new(T2)
	if err := PT2(t2).Extract(ctx, eng); err != nil {
		return eng.handleExtractError(ctx, err)
	}
	t3 := new(T3)
	if err := PT3(t3).Extract(ctx, eng); err != nil {
		return eng.handleExtractError(ctx, err)
	}
	t4 := new(T4)
	if err := PT4(t4).Extract(ctx, eng); err != nil {
		return eng.handleExtractError(ctx, err)
	}
	res, err := h(native, t1, t2, t3, t4)
	if err != nil {
		return eng.handleError(ctx, err)
	}
	return eng.handleOK(ctx, res)
}

// Run5 extracts 5 typed parameters sequentially and executes the native handler.
func Run5[C any, T1, T2, T3, T4, T5 any, PT1 ExtractorPtr[T1], PT2 ExtractorPtr[T2], PT3 ExtractorPtr[T3], PT4 ExtractorPtr[T4], PT5 ExtractorPtr[T5], Res any](
	eng *Engine,
	ctx Context,
	native C,
	h func(C, PT1, PT2, PT3, PT4, PT5) (Res, error),
) error {
	eng = resolveEngine(eng)
	t1 := new(T1)
	if err := PT1(t1).Extract(ctx, eng); err != nil {
		return eng.handleExtractError(ctx, err)
	}
	t2 := new(T2)
	if err := PT2(t2).Extract(ctx, eng); err != nil {
		return eng.handleExtractError(ctx, err)
	}
	t3 := new(T3)
	if err := PT3(t3).Extract(ctx, eng); err != nil {
		return eng.handleExtractError(ctx, err)
	}
	t4 := new(T4)
	if err := PT4(t4).Extract(ctx, eng); err != nil {
		return eng.handleExtractError(ctx, err)
	}
	t5 := new(T5)
	if err := PT5(t5).Extract(ctx, eng); err != nil {
		return eng.handleExtractError(ctx, err)
	}
	res, err := h(native, t1, t2, t3, t4, t5)
	if err != nil {
		return eng.handleError(ctx, err)
	}
	return eng.handleOK(ctx, res)
}
