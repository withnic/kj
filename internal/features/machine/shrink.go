package machine

const (
	defaultShrinkSteps = 100
	halvingFactor      = 2
)

// Shrink は失敗を保持する操作列と、不一致を含む候補の試行数を返す。
func (m Machine[M]) Shrink(result Result, limit int) (Result, int) {
	if limit == 0 {
		limit = defaultShrinkSteps
	}
	attempts := 0
	for result.Failure != nil && len(result.Steps) > 0 && attempts < limit {
		steps := result.Steps
		shrunk := false
		for width := max(1, len(steps)/halvingFactor); width > 0 && !shrunk; width /= halvingFactor {
			for start := 0; start+width <= len(steps) && attempts < limit; start += width {
				candidate := make([]Step, 0, len(steps)-width)
				candidate = append(candidate, steps[:start]...)
				candidate = append(candidate, steps[start+width:]...)
				attempts++
				failure, matched := m.Replay(candidate, result.Terminal)
				if matched && failure != nil && *failure == *result.Failure {
					result.Steps = candidate
					shrunk = true
					break
				}
			}
		}
		if !shrunk {
			break
		}
	}
	return result, attempts
}
