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

// subagentFiles lists the sessions' files named agent-<name><ext>, directly under subagents/ and under
// subagents/workflows/<run>/. The workflow layout is unverified: no transcript with one has been sampled.
func (r *Reader) subagentFiles(sessionIDs []string, name, ext string) ([]string, error) {
	file := agentFilePrefix + name + ext
	var paths []string
	for _, sessionID := range sessionIDs {
		for _, elem := range [][]string{
			{sessionID, subagentsDirName, file},
			{sessionID, subagentsDirName, workflowsDirName, anyEntry, file},
		} {
			found, err := r.projectFiles(sessionID, elem...)
			if err != nil {
				return nil, err
			}
			paths = append(paths, found...)
		}
	}
	return paths, nil
}

// agentMetas reads the sessions' sub-agent metadata, keyed by the tool call that started each one.
func (r *Reader) agentMetas(sessionIDs []string) (map[string]agentMeta, error) {
	paths, err := r.subagentFiles(sessionIDs, anyEntry, metaExt)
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
