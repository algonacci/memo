# Memo — invariants

> Status: **dikonfirmasi owner 30 Nov 2026.**

| ID | Aturan | Cara cek |
|---|---|---|
| MEMO-001 | Isi catatan hanya disimpan sebagai file `.md` UTF-8 di dalam vault; tidak ada isi catatan yang hanya ada di database/index. | integration: hapus index/cache → buka ulang → semua catatan & link utuh |
| MEMO-002 | Memo tidak pernah menulis, memindah, atau menghapus apa pun di luar folder vault yang dibuka (kecuali config/cache app di direktori config user). | unit: semua path tulis lewat satu fungsi yang menolak path di luar vault (termasuk `..` dan symlink keluar) |
| MEMO-003 | Memo tidak menyentuh folder `.obsidian/` maupun dotfolder lain di vault. | integration: vault berisi `.obsidian/` → setelah semua operasi, isinya byte-identik |
| MEMO-004 | Simpan file bersifat atomik (tulis temp lalu rename); crash di tengah simpan tidak menghasilkan file terpotong. | unit: simulasi gagal saat tulis → file lama tetap utuh |
| MEMO-005 | Perubahan file dari luar tidak pernah menimpa edit lokal yang belum tersimpan, dan edit lokal tidak menimpa perubahan disk tanpa konfirmasi user. | unit: state dirty + mtime/hash disk berubah → simpan diblok, dialog konflik |
| MEMO-006 | Untuk setiap link `[[X]]` di catatan A yang ter-resolve ke B, A muncul di backlinks B; dan backlinks B tidak berisi catatan yang tidak me-link B. | property test atas vault acak: backlinks = invers dari forward links |
| MEMO-007 | Rename catatan memperbarui semua link ke catatan itu (termasuk varian `#heading`, `\|alias`, `^block`) dan tidak mengubah teks lain mana pun. | unit + property: diff semua file sebelum/sesudah hanya menyentuh target link lama |
| MEMO-008 | Resolusi `[[Nama]]` deterministik dan kompatibel Obsidian: cocok nama file tanpa ekstensi (case-insensitive), path relatif vault boleh, prioritas sesuai aturan Obsidian "shortest path"; ambigu → ditandai, tidak dipilih acak. | unit: tabel kasus resolusi |
| MEMO-009 | Hapus catatan/folder lewat Memo memindahkan ke Trash/Recycle Bin OS, bukan hapus permanen. | integration per OS |
| MEMO-010 | File I/O, indexing, dan pencarian tidak berjalan di UI thread; UI tetap merespons saat vault besar di-index. | unit/Tester: index 5.000 file sintetis, input tetap diproses selama indexing |
| MEMO-011 | Membuka lalu menyimpan catatan tanpa edit tidak mengubah byte file (line ending CRLF/LF, BOM, trailing newline dipertahankan). | property: round-trip open→save = byte-identik |
| MEMO-012 | Index (link, tag, heading) konsisten dengan isi disk setelah setiap perubahan, baik dari Memo maupun dari luar. | integration: ubah file dari luar → index diperbarui dalam batas waktu wajar |

## Graph view (dikonfirmasi owner 30 Nov 2026)

| ID | Aturan | Cara cek |
|---|---|---|
| GRAPH-001 | Ada garis antara dua catatan tepat ketika salah satu punya link yang ter-resolve ke yang lain (sama dengan backlinks, MEMO-006); satu garis per pasangan. | property test: edge set = pasangan tak berarah dari forward links |
| GRAPH-002 | Local graph depth N berisi tepat node yang jaraknya ≤ N dari catatan aktif (mengikuti link dua arah). | unit: BFS pada vault contoh |
| GRAPH-003 | Perhitungan layout tidak berjalan di UI thread dan berhenti sendiri (energi di bawah ambang atau batas iterasi). | unit/Tester: 5.000 node, frame tetap diproses; simulasi selesai |
| GRAPH-004 | Perubahan index (edit, rename, hapus, perubahan dari luar) memperbarui node/garis; node yang tetap ada mempertahankan posisinya. | unit: update graph, posisi node lama tidak berubah |
| GRAPH-005 | Graph tidak menulis apa pun ke vault (posisi tidak disimpan di vault). | integration: vault byte-identik setelah membuka/menggeser graph |
| GRAPH-007 | Node hantu/tag/yatim tampil persis sesuai pengaturan: mematikan satu jenis menghilangkan semua node jenis itu beserta garisnya, tanpa mengubah node catatan. | unit: build graph dengan tiap kombinasi toggle |
| GRAPH-006 | Klik node membuka catatan yang benar (path node = catatan yang dibuka). | Tester: klik node → tab aktif = path node |
