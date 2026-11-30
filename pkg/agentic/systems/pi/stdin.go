package pi

import "github.com/relux-works/haligward-pantheon/pkg/agentic"

func stdin(agentic.LaunchRequest) (agentic.StdinPayload, error) {
	return agentic.StdinPayload{}, nil
}
