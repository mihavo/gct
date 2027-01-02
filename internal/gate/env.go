package gate

import (
	"fmt"
	"os"
	"strings"
)

func RequireEnv(keys ...string) (map[string]string, error) {
	vals := make(map[string]string, len(keys))
	var missing []string

	for _, k := range keys {
		v, ok := os.LookupEnv(k)
		if !ok {
			missing = append(missing, k)
			continue
		}
		vals[k] = v
	}

	if len(missing) > 0 {
		return nil, fmt.Errorf("missing env vars: %s", strings.Join(missing, ", "))
	}
	return vals, nil
}
