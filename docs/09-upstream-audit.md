# Audit referensi upstream

Audit 25 Desember 2026 untuk pengembangan pkgtrace setelah v0.2.9. Enam referensi utama diperiksa sampai jalur implementasi. Referensi pendukung dipakai untuk memeriksa kontrak ekosistem, pilihan dependensi, dan prosedur pengujian. Nomor revisi di bagian akhir membuat temuan bisa ditelusuri setelah checkout sementara dihapus.

## Temuan utama

| Referensi | Temuan dari sumber | Keputusan untuk pkgtrace |
|---|---|---|
| qp | Registry memilih driver yang lolos `Detect`. Driver menggabungkan pemuatan, resolusi dependensi, dan pengelolaan cache. Pipeline memuat cache, membaca sumber, menyelesaikan relasi, dan menyimpan hasil. Driver Pacman membaca `desc` dengan worker terbatas serta merekonstruksi riwayat dari log. Formatter tabel, key-value, dan JSON terpisah. [Registry](https://github.com/Zweih/qp/blob/bf2bf11123cf/internal/origins/registry.go) · [Driver](https://github.com/Zweih/qp/blob/bf2bf11123cf/api/driver/interface.go) · [Pipeline](https://github.com/Zweih/qp/blob/bf2bf11123cf/internal/pipeline/phase/pipeline.go) · [Pacman](https://github.com/Zweih/qp/blob/bf2bf11123cf/internal/origins/drivers/pacman/fetch.go) | Pertahankan fokus bukti instalasi, inspeksi path, dan tracing. Tambahkan detector melalui registry dengan kemampuan per operasi. Gunakan cache dalam satu eksekusi untuk lookup berulang. Query language, cache persisten, dan history tetap di luar v0.3. |
| Syft | Cataloger menerima context dan resolver filesystem, lalu mengembalikan paket serta relasi. Paket mencatat `FoundBy` dan lokasi bukti. Tag membedakan temuan terpasang dan deklarasi. Cataloger Python membaca metadata instalasi dan lockfile melalui jalur terpisah. [Kontrak](https://github.com/anchore/syft/blob/e6530cfb6c4f/syft/pkg/cataloger.go) · [Model paket](https://github.com/anchore/syft/blob/e6530cfb6c4f/syft/pkg/package.go) · [Tag](https://github.com/anchore/syft/blob/e6530cfb6c4f/syft/cataloging/pkgcataloging/tags.go) · [Python](https://github.com/anchore/syft/blob/e6530cfb6c4f/syft/pkg/cataloger/python/cataloger.go) | Pisahkan input filesystem, hasil normalisasi, dan relasi. Pertahankan identitas per instalasi serta bukti per temuan. Paket dari manifest dan lockfile saja dikecualikan dari inventaris terpasang. |
| lsblk | Registry kolom mengelola nama, lebar, dan jenis data. Tree ditentukan oleh kolom atau opsi tree. Manual menyarankan kolom eksplisit untuk skrip karena default dapat berubah. [Registry kolom](https://github.com/util-linux/util-linux/blob/1bd40cb3c9d8/lsblk-cmd/lsblk.c) · [Kontrak CLI](https://man7.org/linux/man-pages/man8/lsblk.8.html) | Gunakan satu definisi kolom untuk validasi, bantuan, dan perataan tabel. Pertahankan tipe dan envelope JSON pkgtrace. Tambahkan contract test untuk tiap skema output publik. |
| pactree dan pacman-contrib | pactree menghitung relasi maju/mundur dengan libalpm, mengatur kedalaman, dan menghentikan rekursi pada paket yang sudah dikunjungi. Output membedakan provider dari nama kebutuhan virtual. `paclog-pkglist` memproses peristiwa pemasangan dan penghapusan dari log. [Traversal](https://github.com/archlinux/pacman-contrib/blob/f417494a36e8/src/pactree.c) · [Log](https://github.com/archlinux/pacman-contrib/blob/f417494a36e8/src/paclog-pkglist.sh.in) | Pakai pactree sebagai pembanding edge Pacman setelah normalisasi kebutuhan virtual. Pertahankan ambiguitas provider di pkgtrace, serta tes terpisah untuk graph `trace`, batas kedalaman, dan relasi opsional. History dari log perlu cakupan waktu dan penanganan rotasi tersendiri. |
| Expac dan Pacutils | Expac memisahkan data libalpm dari format waktu, ukuran, dan alasan instalasi. `pacfile` mencocokkan file list, sedangkan `pacinfo` membaca metadata dan jenis relasi secara terpisah. [Formatter Expac](https://github.com/falconindy/expac/blob/8dc9ba4f2262/src/package_formatter.cc) · [pacfile](https://github.com/andrewgregory/pacutils/blob/d3998fef76cb/src/pacfile.c) · [pacinfo](https://github.com/andrewgregory/pacutils/blob/d3998fef76cb/src/pacinfo.c) | Pertahankan backend hybrid sekarang. Jadikan Expac dan Pacutils pembanding saat tersedia. Pertimbangkan libalpm hanya setelah ada data performa dan dampak kompatibilitas untuk binary static amd64 dan arm64. |
| ripgrep | Mode output, terminal detection, buffering, dan kebijakan warna ditentukan sebelum rendering. CI menguji fitur dan platform terpisah. [Output](https://github.com/BurntSushi/ripgrep/blob/496a9db8afad/crates/core/flags/hiargs.rs) · [CI](https://github.com/BurntSushi/ripgrep/blob/496a9db8afad/.github/workflows/ci.yml) | Uji PTY dan pipe, stdout dan stderr, serta kode keluar untuk hasil kosong, kesalahan operasi, dan hasil parsial. Pertahankan semantik kode keluar pkgtrace yang sudah terdokumentasi. |

### Batas diferensiasi dari qp

Registry qp yang diaudit berisi 11 driver, termasuk Pacman, Flatpak, pipx, npm, dan Snap. Analisis jalur utama menunjukkan bahwa qp mengutamakan inventaris, relasi, dan filter metadata. Pada jalur yang diperiksa, saya belum menemukan alur umum yang menerima path, mencari owner file dan target symlink, lalu menampilkan prioritas PATH. Temuan itu terbatas pada revisi dan jalur yang diperiksa. Performa qp belum diukur. [Registry](https://github.com/Zweih/qp/blob/bf2bf11123cf/internal/origins/registry.go) · [Alur utama](https://github.com/Zweih/qp/blob/bf2bf11123cf/cmd/qp/main.go) · [Relasi](https://github.com/Zweih/qp/blob/bf2bf11123cf/internal/pkgdata/dependency_resolution.go)

qp mendokumentasikan lisensi GPL-3.0-only. Audit ini mengambil pelajaran desain dan perilaku. Implementasi dan fixture upstream tidak dimasukkan ke repo. pkgtrace tetap memakai Apache-2.0. [Lisensi qp](https://github.com/Zweih/qp/blob/bf2bf11123cf/README.md#license)

## Bukti dan kontrak detector

- **Executable dan aplikasi desktop.** pkgwho memisahkan launcher dari aplikasi, membaca `Exec` serta `TryExec`, dan mengumpulkan bukti path asli serta hasil resolusi. Owner path generik pada jalur yang diperiksa menggunakan dpkg dan Homebrew, dengan jalur khusus untuk Snap, Flatpak, dan pipx. Pacman sendiri memakai `lstat` dan kanonisasi yang mempertahankan komponen symlink terakhir sebelum mencari file list. Uji pkgtrace untuk symlink rusak, symlink direktori, wrapper Flatpak, dan dua executable yang saling membayangi. Simpan owner launcher dan identitas aplikasi sebagai fakta berbeda. [pkgwho](https://github.com/tos-kamiya/pkgwho/blob/e5d001b3916e/src/pkgwho/cli.py) · [Pacman file owner](https://gitlab.archlinux.org/pacman/pacman/-/blob/9c87992f1e53/src/pacman/query.c)
- **Pacman dan AUR.** Pacman membedakan metadata lokal dari sync DB. Penulis DB lokal menghilangkan field alasan ketika nilainya nol, yang menjelaskan paket eksplisit tanpa `%REASON%`. Filter Paru mengecek nama di AUR, sedangkan yay meneruskan `-T` ke Pacman. Pertahankan status keanggotaan katalog, kekuatan kecocokan versi, dan asal instalasi sebagai fakta yang berbeda. Hindari lookup jaringan implisit. [DB Pacman](https://gitlab.archlinux.org/pacman/pacman/-/blob/9c87992f1e53/lib/libalpm/be_local.c) · [Paru](https://github.com/Morganamilo/paru/blob/52aac03c165b/src/sync.rs) · [yay](https://github.com/Jguer/yay/blob/7ba3b2bac8ea/cmd.go)
- **Flatpak dan AppImage.** Sumber Flatpak yang diaudit menyediakan `list --bytes`, tetapi Flatpak 1.18.4 di host belum menawarkannya. Untuk ukuran, uji deteksi kemampuan dan pertahankan nilai tidak diketahui jika output host hanya menyediakan ukuran yang sudah dibulatkan. Gear Lever menghubungkan AppImage ke desktop entry. Runtime AppImage Type 2 menulis marker di offset 8 dan marker alternatif dalam section ELF. Uji file yang diganti nama lewat marker yang didukung dan perluas dukungan marker hanya dengan fixture versi format yang jelas. Baca metadata integrasi lokal tanpa menjalankan AppImage. [Flatpak list](https://github.com/flatpak/flatpak/blob/7f83d9ed987b/app/flatpak-builtins-list.c) · [Gear Lever](https://github.com/mijorus/gearlever/blob/3f10bd65905b/src/providers/AppImageProvider.py) · [Marker Type 2](https://github.com/AppImage/type2-runtime/blob/fedfad51acc2/scripts/build-runtime.sh)
- **uv dan pipx.** Host uv 0.13.9 menyediakan `tool list --show-paths` tanpa opsi JSON. Upstream uv membaca receipt TOML per tool. Receipt adalah bukti hubungan antara environment dan entry point, sedangkan versi yang terpasang perlu dibaca dari metadata distribusi. Pipx memiliki metadata utama, paket injeksi, dan path aplikasi. `pipx list` juga dapat mengambil lock, dan host menyediakan `--skip-maintenance`. Pakai fixture receipt dan metadata sebagai dasar detector yang hanya baca. Uji CLI dengan home sementara sebelum memilihnya sebagai fallback. [uv receipt](https://github.com/astral-sh/uv/blob/26bb5c78b06c/crates/uv-tool/src/receipt.rs) · [pipx JSON](https://github.com/pypa/pipx/blob/0804e40807c3/src/pipx/commands/list_packages.py) · [pipx metadata](https://github.com/pypa/pipx/blob/0804e40807c3/src/pipx/pipx_metadata_file.py)
- **Shim dan binary Go.** Shim mise memilih versi berdasar direktori kerja. Catat path shim dan hasil resolusi sebagai dua unit bukti; fixture perlu menjalankan lookup dari dua direktori dengan versi berbeda. `debug/buildinfo.ReadFile` membaca identitas build Go secara langsung. Metadata tersebut mendukung identifikasi binary dan modul build, sedangkan installer membutuhkan bukti terpisah. [Shim mise](https://github.com/jdx/mise/blob/1006b7dcffff/docs/dev-tools/shims.md) · [Go buildinfo](https://github.com/golang/go/blob/d202d3e01589/src/debug/buildinfo/buildinfo.go)

### Alasan instalasi

Pengujian dengan binary v0.3.0 pada host Arch menunjukkan bahwa seluruh 1.961 paket Pacman punya alasan native. Empat paket pipx dan satu tool uv terbaca sebagai `explicit` berdasarkan metadata instalasi tool. Nilai `unknown` tersisa pada 17 entri Flatpak dan enam AppImage.

qp mengklasifikasikan Flatpak menurut tipe, dengan aplikasi sebagai `explicit` dan runtime sebagai `dependency`. pkgwho memeriksa identitas dan pemilik launcher. Flatpak juga mendukung pemasangan runtime secara eksplisit. Karena tipe dan alasan instalasi menjawab pertanyaan berbeda, pertahankan `unknown` ketika bukti lokal hanya menunjukkan tipe, remote, atau format artifact. Relasi runtime dan tipe aplikasi bisa diekspos sebagai metadata tersendiri. [Flatpak di qp](https://github.com/Zweih/qp/tree/bf2bf11123cf/internal/origins/drivers/flatpak) · [Lookup pkgwho](https://github.com/tos-kamiya/pkgwho/blob/e5d001b3916e/src/pkgwho/cli.py) · [Perintah Flatpak](https://docs.flatpak.org/en/latest/flatpak-command-reference.html)

## Pengukuran host

Linux amd64, Intel Core i7-11800H, Pacman 7.1.0, pactree 1.13.1, dan pkgtrace 0.2.9. Inventaris Pacman berisi 1.961 paket. Setiap baris memakai satu pemanasan dan 12 eksekusi berturut-turut, mengukur waktu proses dari pemanggilan hingga selesai. Output ditangkap, `LC_ALL=C` dan `NO_COLOR=1`. p95 memakai nearest rank, sehingga pada sampel ini sama dengan nilai maksimum. Pengukuran cache dingin belum dilakukan.

| Perintah | Median | p95 |
|---|---:|---:|
| `pkgtrace inspect /usr/bin/bash --json` | 208,6 ms | 309,8 ms |
| `pacman -Qoq -- /usr/bin/bash` | 119,1 ms | 137,9 ms |
| `pkgtrace list --manager pacman --plain` | 655,2 ms | 728,6 ms |
| `pkgtrace deps pacman:bash --json` | 727,9 ms | 823,9 ms |
| `pactree -l -d 1 bash` | 78,9 ms | 111,6 ms |

Utilitas pembanding melakukan kueri yang lebih sempit. Angka ini menetapkan baseline dan menunjukkan jalur yang layak diprofilkan. Pada kode pkgtrace saat ini, graph command memanggil discovery inventaris, dan fase Pacman masih memuat keanggotaan repositori. Ukur waktu scan DB lokal, kueri sync DB, dan pembangunan graph secara terpisah sebelum memilih strategi optimasi.

Sebagai uji semantik, set provider langsung cocok dengan pactree untuk `bash` (3), `pacman` (14), dan `zsh` (3). Perbandingan menggunakan nama provider dari tree pactree. Menggunakan baris `pactree -l` mentah akan salah menyamakan nama kebutuhan virtual seperti `libreadline.so=8-64` dengan nama paket provider. Uji ini belum mencakup graph reverse, provider ambigu, maupun traversal multilevel.

## Blueprint implementasi

```text
Command dan flags
  -> operasi dan metadata yang diperlukan
  -> detector terpilih + bukti / status cakupan per operasi
  -> resolusi target dan PATH
  -> inventaris, provenance, atau graph
  -> hasil kanonik dan renderer
```

1. **Mulai dari satu detector nyata.** Gunakan kontrak internal kecil untuk inventaris dan kemampuan opsional seperti ownership. Siapkan fixture uv atau pipx sebelum mengekstrak abstraksi bersama kedua detector. Hasil parsial boleh memuat paket valid dan alasan cakupan belum lengkap.
2. **Pisahkan operasi.** Exact lookup harus bisa membatasi pembacaan. Graph memakai data relasi lokal dan hanya melakukan enrichment sumber sesudah cakupan graph ditentukan. Inventaris lengkap tetap dapat meminta metadata tambahan. Pakai memoization per eksekusi.
3. **Jaga kontrak bukti.** Identitas instalasi mempertahankan manager, scope, dan ID native. Status PATH menjelaskan kandidat yang dipilih shell. Bukti symlink, kepemilikan file, dan peluncur desktop disimpan terpisah. Relasi menyimpan kebutuhan asli, constraint, kandidat provider, dan alasan unresolved.
4. **Perkuat pengalaman terminal dan skrip.** Tabel memakai lebar tampilan untuk CJK, combining mark, dan karakter kontrol. Pengujian PTY dan pipe mencakup warna dan kode keluar. fzf tetap menggunakan ID hasil yang stabil. Shell completion menawarkan command, alias, dan kolom.
5. **Uji dan distribusikan dengan toolchain sempit.** Kontrak tetap diuji dari fixture dan host Arch. Lanjutkan arsip reproducible, checksum, SBOM, dan smoke test per arsitektur. Masukkan dependensi baru hanya bila masalahnya terukur, dan sertakan dependensi itu pada SBOM.

## Referensi pendukung dan opsi library

- **Terminal.** eza dan bat memberi model pemilihan warna dan fallback untuk pipe. fd membantu menentukan ruang lingkup filesystem dan output yang aman dipipe. fzf menyediakan framing NUL dan filter noninteraktif; integrasi pkgtrace dapat tetap sederhana dengan indeks hasil dan teks yang disanitasi. Uji kasus Unicode sebelum memilih renderer. [eza](https://github.com/eza-community/eza/blob/471bfbc7b03c/man/eza.1.md) · [bat](https://github.com/sharkdp/bat/blob/61398f0338a7/assets/manual/bat.1.in) · [fd](https://github.com/sharkdp/fd/blob/d5e53849ce96/README.md) · [fzf](https://github.com/junegunn/fzf/blob/9438a918fbde/man/man1/fzf.1)
- **Engineering.** Trivy memakai fixture untuk analisis dpkg dan apk. Lazygit menguji builder dan runner command secara terpisah. GoReleaser memberi referensi pipeline checksum dan SBOM. Pecah tes parser dan command runner ketika detector baru masuk. Pertahankan workflow release saat ini sambil menguji reproducibility. [Trivy](https://github.com/aquasecurity/trivy/tree/f698ead61906/pkg/fanal/analyzer/pkg) · [Lazygit](https://github.com/jesseduffield/lazygit/tree/b289ceba9cf6/pkg/commands) · [GoReleaser](https://github.com/goreleaser/goreleaser/tree/cf0a859384e8/internal/pipe)
- **Library.** Cobra layak dievaluasi saat completion dan pemeliharaan help mulai berulang. go-pretty sudah punya logika lebar tampilan, dan fatih/color menyediakan kebijakan ANSI. sahilm/fuzzy merangking subsequence; lithammer/fuzzysearch memisahkan pencocokan subsequence dari skor ranking, sehingga hasil typo perlu diuji sebagai kontrak tersendiri. Untuk v0.3, pakai implementasi yang ada dan tambah fixture untuk menunjukkan kebutuhan migrasi. `debug/buildinfo`, `debug/elf`, JSON/CSV, dan graph in-memory bisa tetap memakai stdlib. [Cobra](https://github.com/spf13/cobra/blob/7e347144575b/completions.go) · [go-pretty](https://github.com/jedib0t/go-pretty/blob/aa519902858c/text/string.go) · [color](https://github.com/fatih/color/blob/820c6ebc21b0/color.go) · [fuzzy](https://github.com/sahilm/fuzzy/blob/89d593d2aa05/fuzzy.go) · [fuzzysearch](https://github.com/lithammer/fuzzysearch/blob/dca6c5c55ce5/fuzzy/fuzzy.go)

## Revisi checkout

| Repository | Commit |
|---|---|
| appimagekit | [`939ff4d4c033`](https://github.com/AppImage/AppImageKit/commit/939ff4d4c033caa0170d0cac643098b5b5664528) |
| bat | [`61398f0338a7`](https://github.com/sharkdp/bat/commit/61398f0338a76f4d0295ef0abe0b326b514322a9) |
| cobra | [`7e347144575b`](https://github.com/spf13/cobra/commit/7e347144575b042e329f09a3d14110197f6d293a) |
| color | [`820c6ebc21b0`](https://github.com/fatih/color/commit/820c6ebc21b06a3a5328297d556a87f91556e577) |
| expac | [`8dc9ba4f2262`](https://github.com/falconindy/expac/commit/8dc9ba4f2262524e3a84f502965e9c0305be07a8) |
| eza | [`471bfbc7b03c`](https://github.com/eza-community/eza/commit/471bfbc7b03cbac8c738e8d9050edb06ee79132a) |
| fd | [`d5e53849ce96`](https://github.com/sharkdp/fd/commit/d5e53849ce96ee1dd8a9a8daa50942bc820d7811) |
| flatpak | [`7f83d9ed987b`](https://github.com/flatpak/flatpak/commit/7f83d9ed987b3bc00aeff005cca4ff7df09f635a) |
| fuzzy | [`89d593d2aa05`](https://github.com/sahilm/fuzzy/commit/89d593d2aa056a0fcb5c7081e6285ede3d4cd72e) |
| fuzzysearch | [`dca6c5c55ce5`](https://github.com/lithammer/fuzzysearch/commit/dca6c5c55ce58eeb41aae2524f98e5e580965a29) |
| fzf | [`9438a918fbde`](https://github.com/junegunn/fzf/commit/9438a918fbdefe05b1ead1fcfe598d906c3011f1) |
| gearlever | [`3f10bd65905b`](https://github.com/mijorus/gearlever/commit/3f10bd65905b6aa1fbff10c28051e88e143c2b8a) |
| go | [`d202d3e01589`](https://github.com/golang/go/commit/d202d3e015894fd6c6157e661238197cd142d12c) |
| go-pretty | [`aa519902858c`](https://github.com/jedib0t/go-pretty/commit/aa519902858cec07e81c56ca665a546138e266ff) |
| goreleaser | [`cf0a859384e8`](https://github.com/goreleaser/goreleaser/commit/cf0a859384e83ea2e4b1a45cdd04864a2ccfcf0d) |
| lazygit | [`b289ceba9cf6`](https://github.com/jesseduffield/lazygit/commit/b289ceba9cf68f8ac9119aad095ce656e355bd0a) |
| mise | [`1006b7dcffff`](https://github.com/jdx/mise/commit/1006b7dcffffc47096bea42c34103897854a554c) |
| pacman | [`9c87992f1e53`](https://gitlab.archlinux.org/pacman/pacman/-/commit/9c87992f1e536dbc8f31576a08d06f09a1ac6931) |
| pacman-contrib | [`f417494a36e8`](https://github.com/archlinux/pacman-contrib/commit/f417494a36e8d428be066963c5f309ed199851ae) |
| pacutils | [`d3998fef76cb`](https://github.com/andrewgregory/pacutils/commit/d3998fef76cb930195664db45dcc38ac8a72e410) |
| paru | [`52aac03c165b`](https://github.com/Morganamilo/paru/commit/52aac03c165b25c82fa6ddac2c184cc0c71eb93b) |
| pipx | [`0804e40807c3`](https://github.com/pypa/pipx/commit/0804e40807c333b5fac3a3432747054ae26eed91) |
| pkgwho | [`e5d001b3916e`](https://github.com/tos-kamiya/pkgwho/commit/e5d001b3916e7036008ac1a43a0ae84142eb4036) |
| qp | [`bf2bf11123cf`](https://github.com/Zweih/qp/commit/bf2bf11123cf584a92469c9c80c497cb7375597f) |
| ripgrep | [`496a9db8afad`](https://github.com/BurntSushi/ripgrep/commit/496a9db8afade4e21334133af92fabff15f7cf4e) |
| syft | [`e6530cfb6c4f`](https://github.com/anchore/syft/commit/e6530cfb6c4fd1167c91d92f83007f2750218462) |
| trivy | [`f698ead61906`](https://github.com/aquasecurity/trivy/commit/f698ead619065499739c2ee71d6dd648e958ff37) |
| type2-runtime | [`fedfad51acc2`](https://github.com/AppImage/type2-runtime/commit/fedfad51acc2860b2916a1eef32ba4a500ff31ef) |
| util-linux | [`1bd40cb3c9d8`](https://github.com/util-linux/util-linux/commit/1bd40cb3c9d873903adf1181b6e40036e0f9eed4) |
| uv | [`26bb5c78b06c`](https://github.com/astral-sh/uv/commit/26bb5c78b06c26b55bf29f766eeb5ab703ad0f1d) |
| yay | [`7ba3b2bac8ea`](https://github.com/Jguer/yay/commit/7ba3b2bac8ea3feb53ac7ffc015481800a96418c) |
