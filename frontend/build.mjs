import { copyFile } from 'node:fs/promises'
await Promise.all(['index.html','style.css','cover.svg','tape.svg'].map(f => copyFile(f, 'dist/' + f)))
