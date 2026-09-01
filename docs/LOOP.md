# Loop permanente (ahorrar tokens)

Cada fuego del scheduler **no** implementa en Grok. Delega a Codex:

```
C:\Users\Administrator\AppData\Local\Programs\OpenAI\Codex\bin\codex.exe exec --dangerously-bypass-approvals-and-sandbox -C C:\Users\Administrator\portero "<una tarea concreta>"
```

Si el binario acepta `codex --yolo`, úsalo como alias de lo mismo.

- Un solo `codex exec` por fuego. No polls. No emulador.
- Repo: `C:\Users\Administrator\portero` · `https://github.com/pabloalvarez99/portero.git` · `main`
- Web vitrina: https://acceso-residencial-one.vercel.app (no abre rejas)
