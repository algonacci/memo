# Memo

> Status: **dikonfirmasi owner 30 Nov 2026** ("Setuju semua").

## Tujuan

Aplikasi catatan desktop "ala-ala Obsidian": catatan disimpan sebagai file
Markdown biasa di satu folder (vault) di disk, saling terhubung lewat
`[[wikilink]]`, dan bisa dicari serta dinavigasi cepat pakai keyboard.
Dibangun dengan Go + MyGo native, mengikuti standar navigasi/UX app
GUI-Desktop-Apps lain. Vault tetap bisa dibuka di Obsidian (dan sebaliknya)
tanpa konversi: file milik user, bukan milik Memo.

## Di luar scope (versi pertama)

- Sync/cloud, kolaborasi, akun, enkripsi vault.
- Plugin/extension system, community theme.
- Canvas, whiteboard, PDF annotation, kalender/daily-notes plugin.
- Publish ke web.
- Fitur AI.
- Mobile.
- Editor WYSIWYG/live-preview inline ala Obsidian (versi pertama: mode
  edit source + mode preview terpisah/split).
- Menulis atau mengubah folder `.obsidian/` milik Obsidian.
- Database proprietary sebagai sumber kebenaran isi catatan (index boleh
  ada, tapi selalu bisa dibangun ulang dari file).

## Aktor dan alur

Satu aktor: owner, di salah satu dari empat workstation (Windows, atlas,
dua Mac).

1. Buka Memo → pilih/buat folder vault (vault terakhir dibuka otomatis).
2. Sidebar kiri: file tree vault (folder + `.md`). Buat/rename/hapus/pindah
   catatan dan folder.
3. Klik catatan → buka di tab editor. Ketik Markdown; tersimpan otomatis.
4. Ketik `[[` → muncul saran nama catatan; pilih → link jadi. Ctrl/Cmd+klik
   link (atau di preview, klik) → buka catatan tujuan; kalau belum ada,
   catatan dibuat.
5. Panel kanan: **backlinks** (catatan lain yang me-link ke catatan aktif)
   dan **outline** (heading).
6. Ctrl/Cmd+O: quick switcher (cari nama catatan, fuzzy). Ctrl/Cmd+Shift+F:
   cari teks di seluruh vault. Ctrl/Cmd+K (atau Ctrl/Cmd+P): command palette.
7. Toggle preview Markdown (render native) atau split edit|preview.
8. `#tag` di isi catatan terdeteksi; panel tag menampilkan daftar tag dan
   catatan per tag.
9. Rename catatan → semua `[[link]]` yang menunjuk ke catatan itu ikut
   diperbarui.

## Contoh konkret

| Input / situasi | Hasil yang diharapkan |
|---|---|
| Buka folder kosong sebagai vault | Vault kosong, tombol "New note"; tidak ada file tambahan dibuat kecuali yang user buat |
| Buka vault Obsidian yang sudah ada | Semua `.md` tampil; `.obsidian/` diabaikan dan tidak disentuh |
| Ketik `Lihat [[Rapat 30 Nov]]`, catatan itu ada | Link aktif; `Rapat 30 Nov.md` menampilkan backlink dari catatan ini |
| `[[Ide Baru]]` belum ada, lalu diklik | `Ide Baru.md` dibuat di folder default, lalu dibuka |
| `[[Rapat 30 Nov#Agenda]]` / `[[Rapat 30 Nov\|rapat]]` | Buka catatan dan lompat ke heading Agenda / tampil teks "rapat" di preview |
| Rename `Rapat 30 Nov` → `Rapat Q4` | File di-rename; semua `[[Rapat 30 Nov...]]` di vault jadi `[[Rapat Q4...]]` |
| File diubah dari luar (editor lain, git pull) saat tidak ada edit lokal | Isi di Memo ikut ter-reload |
| File diubah dari luar saat ada edit lokal belum tersimpan | Tidak menimpa diam-diam; user ditanya (pakai versi disk / versi saya) |
| Hapus catatan | Masuk Recycle Bin/Trash OS, bukan dihapus permanen |
| Vault ~5.000 catatan | Quick switcher & search tetap responsif; UI tidak beku saat indexing |
| Dua catatan sama nama di folder berbeda, `[[Nama]]` | Resolusi mengikuti aturan di INV (path terpendek / folder yang sama); ambiguitas ditandai |

## Aturan

Lihat [invariants.md](invariants.md): MEMO-001 s/d MEMO-012.

## Keputusan (dikonfirmasi 30 Nov 2026)

1. Graph view: **tidak** di v1 (kandidat v2).
2. Editor: mode source (`ui/editor` MyGo) + preview Markdown native, bisa
   toggle atau split edit|preview. Bukan live-preview inline.
   Owner 30 Nov: app selalu dibuka di mode **preview** (jarang edit);
   catatan baru (Ctrl+N, daily, link ke catatan belum ada) pindah ke edit.
3. Catatan baru dari link yang belum ada: dibuat di **root vault**.
4. Daily notes masuk v1: Ctrl/Cmd+D buka/buat `YYYY-MM-DD.md` di root vault.
5. Gambar `![[gambar.png]]` dan `![](path)` **ditampilkan** di preview v1;
   paste gambar dari clipboard = v2.
6. Satu vault per jendela + daftar vault terakhir.
7. Frontmatter YAML `tags:` dan `aliases:` dibaca (tag & alias link),
   read-only, tanpa editor properti.
8. Tema: System/Light/Dark.

## Keputusan terbuka

Tidak ada saat ini. Hal baru yang tidak diputuskan di atas: tanya owner.
