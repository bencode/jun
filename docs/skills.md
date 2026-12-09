# Skills

**Skills**, in the side bar beside Files, lists the [agent skills](https://agentskills.io) your agents can use, to read them. It only shows them: agents load skills themselves.

## Which skills

A skill is a directory with a `SKILL.md`. Skills lists two groups:

- **Project**: the skills in the project's directory, and in each directory above it up to the top of its Git repository: `.agents/skills`, `.claude/skills`, `.codex/skills`, `.pi/skills`, `.pi/agent/skills`, `.agent/skills`, `_agents/skills` and `_agent/skills`.
- **Global**: your own skills, for every project:

| Agent | Directory |
|---|---|
| Shared | `~/.agents/skills` |
| Claude Code | `skills` in each folder of `claude.configDirs` in the [settings file](settings.md), else in `CLAUDE_CONFIG_DIR`, else `~/.claude/skills` |
| Codex | `skills` in `CODEX_HOME`, else `~/.codex/skills` |
| Pi | `skills` in `PI_CODING_AGENT_DIR`, else `~/.pi/agent/skills` |
| Antigravity CLI | `skills` in `AGY_CONFIG_DIR`, else `~/.gemini/config/skills` |

- A skill linked from several of these directories shows once, with where it was found after its name, such as `.agents · .claude`. Two different directories with the same name show as two skills.
- Hidden directories and those without a `SKILL.md` are left out.

## Reading a skill

- **Click** a skill to open its directory, and a file in it to show it in a preview tab, as in [Files](files.md#opening-files): **double click** or **Enter** keeps it in a tab of its own. A `SKILL.md` tab is titled with the skill's name.
- **Filter skills**, at the top, keeps the skills whose name or directories have every word typed.
- **⟳** reads the skills again; Jun reads them again when `claude.configDirs` changes too.
- A skill lists 500 files at most. Its files show read-only.
