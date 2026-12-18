package stash

func putStrings(in map[string]any, fields map[string]string) {
	for k, v := range fields {
		if v != "" {
			in[k] = v
		}
	}
}

func putLists(in map[string]any, fields map[string][]string) {
	for k, v := range fields {
		if len(v) > 0 {
			in[k] = v
		}
	}
}

func putStringPtrs(in map[string]any, fields map[string]*string) {
	for k, v := range fields {
		if v != nil {
			in[k] = *v
		}
	}
}

func putListPtrs(in map[string]any, fields map[string][]string) {
	for k, v := range fields {
		if v != nil {
			in[k] = v
		}
	}
}

func putBools(in map[string]any, fields map[string]*bool) {
	for k, v := range fields {
		if v != nil {
			in[k] = *v
		}
	}
}
