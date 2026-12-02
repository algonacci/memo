# Memo

Aplikasi catatan desktop ala Obsidian, Go + [MyGo](https://mygo.egoist.dev)
native UI. Catatan adalah file Markdown biasa di satu folder (vault); vault
yang sama tetap bisa dibuka di Obsidian. Scope dan aturan: lihat
[`specification/`](specification/requirements.md).

## Fitur v1

- Buka folder apa pun sebagai vault; daftar vault terakhir.
- File tree: catatan dan folder baru, rename, hapus (ke Recycle Bin/Trash).
- Tab editor Markdown (`ui/editor`) dengan simpan otomatis; heading tampil
  lebih besar.
- Selalu dibuka di mode **Preview**; Edit / Split lewat tombol atau
  `Ctrl/Cmd+E`. Catatan baru langsung masuk mode edit.
- `[[wikilink]]` dengan saran nama catatan saat mengetik `[[`;
  `[[Catatan#Heading|label]]`, `[[Catatan#^block]]`, `![[gambar.png]]`.
  Ctrl/Cmd+klik link di editor atau klik di preview untuk membuka;
  link ke catatan yang belum ada membuat catatan di root vault.
- Rename catatan/folder memperbarui semua link yang menunjuk ke sana.
- Panel kanan: backlinks, graph lokal mini, outline.
- Graph view (`Ctrl/Cmd+G`): global atau lokal (kedalaman 1–3), node
  catatan / hantu (link ke catatan yang belum ada) / tag, zoom (scroll),
  geser, drag node, hover menyorot tetangga, klik membuka catatan, filter
  nama. Pengaturan ⚙: tampilkan hantu, tag, yatim, kedalaman lokal, dan
  mini graph di panel kanan (disimpan di setting Memo, bukan di vault).
- Panel tag (`#tag` dan `tags:` di frontmatter); `aliases:` ikut dipakai
  untuk resolusi link.
- Quick switcher (`Ctrl/Cmd+O`), cari di semua catatan (`Ctrl/Cmd+Shift+F`),
  command palette (`Ctrl/Cmd+K`, `Ctrl/Cmd+P` tetap jalan), daily note (`Ctrl/Cmd+D`).
- Perubahan file dari luar (editor lain, `git pull`) diikuti; kalau ada edit
  lokal yang belum tersimpan, Memo bertanya dulu, tidak menimpa diam-diam.
- Tema System / Light / Dark (menu vault di kiri atas atau command palette).

Memo tidak menyentuh `.obsidian/` atau folder bertitik lain. Pengaturan Memo
sendiri disimpan di folder config user, bukan di vault.

## Shortcut

| Tombol | Aksi |
|---|---|
| Ctrl/Cmd+O | Quick switcher (cari / buat catatan) |
| Ctrl/Cmd+K / Ctrl/Cmd+P | Command palette (juga tombol cari di kanan header) |
| Ctrl/Cmd+N | Catatan baru |
| Ctrl/Cmd+D | Daily note `YYYY-MM-DD.md` |
| Ctrl/Cmd+E | Edit ↔ preview |
| Ctrl/Cmd+G | Graph view |
| Ctrl/Cmd+F | Cari di tampilan aktif (editor, filter graph, atau panel cari) |
| Ctrl/Cmd+Shift+F | Cari di semua catatan |
| Ctrl/Cmd+B atau Ctrl/Cmd+\\ / Ctrl/Cmd+Shift+\\ | Sidebar kiri / kanan |
| Ctrl/Cmd+W | Tutup tab |
| Ctrl+Tab / Ctrl+Shift+Tab | Tab berikut / sebelum |
| F2 | Rename |
| Ctrl/Cmd+/ | Daftar shortcut |

## Develop

```sh
go test ./...
go vet ./... && go tool mygo vet .
go run .
```

## Build dan install

```sh
go tool mygo build -platform windows/amd64   # atau linux/amd64, darwin/arm64
```

Windows: jalankan `build/windows-amd64/memo-setup-<versi>-amd64.exe /S`
(install per-user ke `%LOCALAPPDATA%\Programs\Memo`). Linux:
`build/linux-amd64/install.sh`. macOS: salin bundle `.app` ke `/Applications`.
