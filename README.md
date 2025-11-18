# testo-resumado-agento

> artefarita inteligento agento por resumi testaj kazoj

## Usage

```bash
./resumu [flags]
```

### Command-line Flags

- `-p, --prompt string`: Initial prompt to send to the agent (required)
- `-m, --model string`: Ollama model to use (default: "granite4:3b-h"). Must be pulled before using.
- `-d, --working-directory string`: Working directory for the agent (defaults to current directory)

### Example

```bash
./resumu --prompt "Please search for the word resumado in any markdown files in the current directory. Show the first 10 lines of each file that contains the word resumado."
```

Or with a custom model and working directory:

```bash
./resumu -p "Analyze the Go code in this directory" -m "llama3.2:3b" -d /path/to/project
```
