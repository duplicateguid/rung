package claude

import (
	"path/filepath"
	"strings"
)

// agentMeta is the part of a sub-agent's agent-<id>.meta.json the reader uses.
type agentMeta struct {
	AgentType string `json:"agentType"`
	ToolUseID string `json:"toolUseId"`
	agentID   string
}

// agentMetas reads a session's sub-agent metadata, keyed by the tool call that started each one.
func (r *Reader) agentMetas(sessionID string) (map[string]agentMeta, error) {
	paths, err := r.projectFiles(sessionID, sessionID, subagentsDirName, agentFilePrefix+anyEntry+metaExt)
	if err != nil {
		return nil, err
	}
	metas := map[string]agentMeta{}
	for _, path := range paths {
		var meta agentMeta
		if _, err := readJSON(path, &meta); err != nil {
			return nil, err
		}
		meta.agentID = agentID(path, metaExt)
		metas[meta.ToolUseID] = meta
	}
	return metas, nil
}

// agentID reads the agent id from an agent-<id><ext> file name.
func agentID(path, ext string) string {
	return strings.TrimSuffix(strings.TrimPrefix(filepath.Base(path), agentFilePrefix), ext)
}
