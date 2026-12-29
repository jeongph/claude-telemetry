---
description: Remove Claude Code status line configuration
allowed-tools: [Bash, Read, Edit, AskUserQuestion]
---

# Status Line Removal

You are removing the claude-telemetry status line configuration.

## Execution Flow

Execute steps 1 → 2 → 3 → 4 sequentially. Do NOT skip steps.

---

## Step 1: Detect Language

1. Read `~/.claude/settings.json`
2. Check the `language` field
3. Map it by the language it names, regardless of case or spelling (`"korean"`, `"한국어"`, `"ko"` → ko; `"japanese"`, `"日本語"` → ja; `"Simplified Chinese"`, `"中文"` → zh; `"english"` → en). Default: en
4. Use this language for ALL user-facing text

---

## Step 2: Confirm Removal

Call AskUserQuestion with EXACTLY this structure (translate to detected language):

```json
{
  "questions": [{
    "question": "<translated: Remove the status line configuration? This will delete config, binary, cache, and disable the status line.>",
    "header": "Remove",
    "multiSelect": false,
    "options": [
      {
        "label": "<translated: Remove all>",
        "description": "<translated: Delete config, binary, cache directory, and remove statusLine from settings.json>"
      },
      {
        "label": "<translated: Config only>",
        "description": "<translated: Delete config file only, keep binary and statusLine entry>"
      },
      {
        "label": "<translated: Cancel>",
        "description": "<translated: Do nothing>"
      }
    ]
  }]
}
```

**If user selects "Cancel"**, output a cancellation message and stop.

---

## Step 3: Remove Configuration

Based on user choice:

### "Remove all"

1. Run the tested cleanup path in the binary (removes statusLine from settings.json with backup, deletes config/binary/marker, neutralizes run.sh):
   ```bash
   ~/.claude/statusline/bin/claude-telemetry --self-uninstall && echo "CLEANED" || echo "FALLBACK"
   ```
2. If `CLEANED` → proceed to Step 4. A backup was saved at `~/.claude/settings.json.claude-telemetry.bak`.
3. If `FALLBACK` (binary missing or failed) → do it manually:
   1. Remove files:
      ```bash
      rm -rf ~/.claude/statusline/
      ```
   2. Read `~/.claude/settings.json`
   3. Remove the `"statusLine"` entry from the JSON using Edit tool
   4. Verify settings.json is still valid JSON:
      ```bash
      python3 -c "import json; json.load(open('$HOME/.claude/settings.json'))" 2>/dev/null || echo "INVALID"
      ```
      If invalid, warn the user and suggest manual fix.

### "Config only"

1. Delete config file only:
   ```bash
   rm -f ~/.claude/statusline/config.json
   ```

---

## Step 4: Done

Output a completion message. Translate to detected language. Use the template that matches the user's Step 2 choice.

### For "Remove all"

```
Status line configuration has been removed. Restart Claude Code to apply.

Your previous settings.json was backed up to:
  ~/.claude/settings.json.claude-telemetry.bak
To restore it, move that file back over ~/.claude/settings.json.

This removed the status line configuration only — the plugin is still installed.
To remove the plugin entirely: /plugin uninstall claude-telemetry

To set up again: /claude-telemetry:setup
```

A harmless stub may remain at ~/.claude/statusline/run.sh — you can delete the
~/.claude/statusline directory after restarting.

### For "Config only"

```
The status line config file has been deleted (binary and statusLine entry kept).
The status line now falls back to default settings. Restart Claude Code to apply.

To reconfigure: /claude-telemetry:setup
```

---

## Rules

- Be concise — no explanations unless asked
- Use detected language consistently
- Follow AskUserQuestion structure EXACTLY as specified
- Do NOT modify `${CLAUDE_PLUGIN_ROOT}/scripts/run.sh`
- Do NOT uninstall the plugin itself — only remove configuration
