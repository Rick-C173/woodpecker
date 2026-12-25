package repo

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSearchThresholdsMaxDistance(t *testing.T) {
	assert.Equal(t, DefaultVectorMaxDistance, (SearchThresholds{}).maxDistance(), "零值取默认 0.85")
	assert.Equal(t, 0.3, (SearchThresholds{MaxDistance: 0.3}).maxDistance())
	assert.Equal(t, 0.0, (SearchThresholds{MaxDistance: 0, MaxDistanceSet: true}).maxDistance(), "显式距离 0 不回退默认")
	assert.Equal(t, 1.0, (SearchThresholds{MaxDistance: 1, MaxDistanceSet: true}).maxDistance())
}
