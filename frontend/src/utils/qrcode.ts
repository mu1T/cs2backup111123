/**
 * Zero-dependency ISO/IEC 18004 QR Code encoder (Byte mode, Error Correction Level M, Versions 1–10).
 * Produces an exact boolean module matrix and a single SVG `<path>` string for crisp, scalable rendering
 * without external libraries or `v-html` injection.
 */

export interface QrCodeSvgData {
  version: number
  size: number
  quietZone: number
  viewBox: string
  pathData: string
  modules: boolean[][]
}

interface VersionSpec {
  version: number
  ecPerBlock: number
  g1Blocks: number
  g1Data: number
  g2Blocks: number
  g2Data: number
  alignCenters: number[]
}

// ISO/IEC 18004 Table 9 — ECC Level M (15% recovery), Versions 1–10 (up to 213 UTF-8 bytes)
const VERSION_SPECS_M: VersionSpec[] = [
  { version: 1, ecPerBlock: 10, g1Blocks: 1, g1Data: 16, g2Blocks: 0, g2Data: 0, alignCenters: [] },
  { version: 2, ecPerBlock: 16, g1Blocks: 1, g1Data: 28, g2Blocks: 0, g2Data: 0, alignCenters: [6, 18] },
  { version: 3, ecPerBlock: 26, g1Blocks: 1, g1Data: 44, g2Blocks: 0, g2Data: 0, alignCenters: [6, 22] },
  { version: 4, ecPerBlock: 18, g1Blocks: 2, g1Data: 32, g2Blocks: 0, g2Data: 0, alignCenters: [6, 26] },
  { version: 5, ecPerBlock: 24, g1Blocks: 2, g1Data: 43, g2Blocks: 0, g2Data: 0, alignCenters: [6, 30] },
  { version: 6, ecPerBlock: 16, g1Blocks: 4, g1Data: 27, g2Blocks: 0, g2Data: 0, alignCenters: [6, 34] },
  { version: 7, ecPerBlock: 18, g1Blocks: 4, g1Data: 31, g2Blocks: 0, g2Data: 0, alignCenters: [6, 22, 38] },
  { version: 8, ecPerBlock: 22, g1Blocks: 2, g1Data: 38, g2Blocks: 2, g2Data: 39, alignCenters: [6, 24, 42] },
  { version: 9, ecPerBlock: 22, g1Blocks: 3, g1Data: 36, g2Blocks: 2, g2Data: 37, alignCenters: [6, 26, 46] },
  { version: 10, ecPerBlock: 26, g1Blocks: 4, g1Data: 43, g2Blocks: 1, g2Data: 44, alignCenters: [6, 28, 50] },
]

// GF(256) lookup tables with primitive polynomial x^8 + x^4 + x^3 + x^2 + 1 (0x11d)
const GF_EXP = new Uint8Array(512)
const GF_LOG = new Uint8Array(256)
{
  let x = 1
  for (let i = 0; i < 255; i++) {
    GF_EXP[i] = x
    GF_LOG[x] = i
    x <<= 1
    if (x & 0x100) x ^= 0x11d
  }
  for (let i = 255; i < 512; i++) {
    GF_EXP[i] = GF_EXP[i - 255]
  }
}

function gfMul(a: number, b: number): number {
  if (a === 0 || b === 0) return 0
  return GF_EXP[GF_LOG[a] + GF_LOG[b]]
}

function rsGeneratorPoly(degree: number): Uint8Array {
  let poly = new Uint8Array([1])
  for (let i = 0; i < degree; i++) {
    const next = new Uint8Array(poly.length + 1)
    const factor = GF_EXP[i]
    for (let j = 0; j < poly.length; j++) {
      next[j] ^= poly[j]
      next[j + 1] ^= gfMul(poly[j], factor)
    }
    poly = next
  }
  return poly
}

function rsComputeEcc(data: Uint8Array, ecCount: number): Uint8Array {
  const gen = rsGeneratorPoly(ecCount)
  const rem = new Uint8Array(ecCount)
  for (let i = 0; i < data.length; i++) {
    const factor = data[i] ^ rem[0]
    rem.copyWithin(0, 1)
    rem[ecCount - 1] = 0
    if (factor !== 0) {
      for (let j = 0; j < ecCount; j++) {
        rem[j] ^= gfMul(gen[j + 1], factor)
      }
    }
  }
  return rem
}

function encodeUtf8Bytes(text: string): Uint8Array {
  if (typeof TextEncoder !== 'undefined') {
    return new TextEncoder().encode(text)
  }
  const bytes: number[] = []
  for (let i = 0; i < text.length; i++) {
    const c = text.charCodeAt(i)
    if (c < 0x80) {
      bytes.push(c)
    } else if (c < 0x800) {
      bytes.push(0xc0 | (c >> 6), 0x80 | (c & 0x3f))
    } else {
      bytes.push(0xe0 | (c >> 12), 0x80 | ((c >> 6) & 0x3f), 0x80 | (c & 0x3f))
    }
  }
  return new Uint8Array(bytes)
}

function chooseVersionSpec(byteLen: number): VersionSpec {
  for (const spec of VERSION_SPECS_M) {
    const totalDataBytes = spec.g1Blocks * spec.g1Data + spec.g2Blocks * spec.g2Data
    const countBits = spec.version <= 9 ? 8 : 16
    const headerBits = 4 + countBits
    const capacityBytes = Math.floor((totalDataBytes * 8 - headerBits) / 8)
    if (byteLen <= capacityBytes) {
      return spec
    }
  }
  throw new Error('QR code input exceeds supported length (max 213 bytes)')
}

function buildDataCodewords(payload: Uint8Array, spec: VersionSpec): Uint8Array {
  const totalDataBytes = spec.g1Blocks * spec.g1Data + spec.g2Blocks * spec.g2Data
  const bits: number[] = []
  const pushBits = (val: number, len: number) => {
    for (let i = len - 1; i >= 0; i--) {
      bits.push((val >>> i) & 1)
    }
  }

  // Byte mode indicator (0100) + character count
  pushBits(0b0100, 4)
  pushBits(payload.length, spec.version <= 9 ? 8 : 16)
  for (let i = 0; i < payload.length; i++) {
    pushBits(payload[i], 8)
  }

  // Terminator up to 4 zero bits
  const totalDataBits = totalDataBytes * 8
  const termLen = Math.min(4, totalDataBits - bits.length)
  for (let i = 0; i < termLen; i++) bits.push(0)

  // Pad to byte boundary
  while (bits.length % 8 !== 0) bits.push(0)

  const out = new Uint8Array(totalDataBytes)
  const byteCount = bits.length / 8
  for (let i = 0; i < byteCount; i++) {
    let b = 0
    for (let j = 0; j < 8; j++) {
      b = (b << 1) | bits[i * 8 + j]
    }
    out[i] = b
  }

  // Alternating pad bytes 0xEC, 0x11
  let padToggle = 0
  for (let i = byteCount; i < totalDataBytes; i++) {
    out[i] = padToggle === 0 ? 0xec : 0x11
    padToggle ^= 1
  }
  return out
}

function interleaveBlocks(dataCodewords: Uint8Array, spec: VersionSpec): Uint8Array {
  const dataBlocks: Uint8Array[] = []
  const ecBlocks: Uint8Array[] = []
  let offset = 0

  for (let i = 0; i < spec.g1Blocks; i++) {
    const blk = dataCodewords.slice(offset, offset + spec.g1Data)
    offset += spec.g1Data
    dataBlocks.push(blk)
    ecBlocks.push(rsComputeEcc(blk, spec.ecPerBlock))
  }
  for (let i = 0; i < spec.g2Blocks; i++) {
    const blk = dataCodewords.slice(offset, offset + spec.g2Data)
    offset += spec.g2Data
    dataBlocks.push(blk)
    ecBlocks.push(rsComputeEcc(blk, spec.ecPerBlock))
  }

  const maxDataLen = Math.max(spec.g1Data, spec.g2Data)
  const totalBytes = dataCodewords.length + (spec.g1Blocks + spec.g2Blocks) * spec.ecPerBlock
  const result = new Uint8Array(totalBytes)
  let idx = 0

  for (let col = 0; col < maxDataLen; col++) {
    for (const blk of dataBlocks) {
      if (col < blk.length) result[idx++] = blk[col]
    }
  }
  for (let col = 0; col < spec.ecPerBlock; col++) {
    for (const blk of ecBlocks) {
      result[idx++] = blk[col]
    }
  }
  return result
}

function bchFormatBits(ecFormatIndicator: number, mask: number): number {
  const data = (ecFormatIndicator << 3) | mask
  let rem = data << 10
  for (let i = 4; i >= 0; i--) {
    if ((rem >>> (i + 10)) & 1) {
      rem ^= 0x537 << i
    }
  }
  return ((data << 10) | rem) ^ 0x5412
}

function bchVersionBits(version: number): number {
  let rem = version << 12
  for (let i = 5; i >= 0; i--) {
    if ((rem >>> (i + 12)) & 1) {
      rem ^= 0x1f25 << i
    }
  }
  return (version << 12) | rem
}

function applyMaskBit(mask: number, r: number, c: number): boolean {
  switch (mask) {
    case 0:
      return (r + c) % 2 === 0
    case 1:
      return r % 2 === 0
    case 2:
      return c % 3 === 0
    case 3:
      return (r + c) % 3 === 0
    case 4:
      return (Math.floor(r / 2) + Math.floor(c / 3)) % 2 === 0
    case 5:
      return ((r * c) % 2) + ((r * c) % 3) === 0
    case 6:
      return (((r * c) % 2) + ((r * c) % 3)) % 2 === 0
    case 7:
      return (((r + c) % 2) + ((r * c) % 3)) % 2 === 0
    default:
      return false
  }
}

function evaluatePenalty(m: boolean[][]): number {
  const n = m.length
  let penalty = 0

  // Rule 1: 5+ same-color modules in row/col
  for (let r = 0; r < n; r++) {
    let runLen = 1
    for (let c = 1; c < n; c++) {
      if (m[r][c] === m[r][c - 1]) {
        runLen++
      } else {
        if (runLen >= 5) penalty += 3 + (runLen - 5)
        runLen = 1
      }
    }
    if (runLen >= 5) penalty += 3 + (runLen - 5)
  }
  for (let c = 0; c < n; c++) {
    let runLen = 1
    for (let r = 1; r < n; r++) {
      if (m[r][c] === m[r - 1][c]) {
        runLen++
      } else {
        if (runLen >= 5) penalty += 3 + (runLen - 5)
        runLen = 1
      }
    }
    if (runLen >= 5) penalty += 3 + (runLen - 5)
  }

  // Rule 2: 2x2 same-color blocks
  for (let r = 0; r < n - 1; r++) {
    for (let c = 0; c < n - 1; c++) {
      const v = m[r][c]
      if (v === m[r][c + 1] && v === m[r + 1][c] && v === m[r + 1][c + 1]) {
        penalty += 3
      }
    }
  }

  // Rule 3: Finder-like 1:1:3:1:1 patterns
  const matchFinderLike = (arr: boolean[]): number => {
    let hits = 0
    for (let i = 0; i <= arr.length - 11; i++) {
      const p1 =
        arr[i] &&
        !arr[i + 1] &&
        arr[i + 2] &&
        arr[i + 3] &&
        arr[i + 4] &&
        !arr[i + 5] &&
        arr[i + 6] &&
        !arr[i + 7] &&
        !arr[i + 8] &&
        !arr[i + 9] &&
        !arr[i + 10]
      const p2 =
        !arr[i] &&
        !arr[i + 1] &&
        !arr[i + 2] &&
        !arr[i + 3] &&
        arr[i + 4] &&
        !arr[i + 5] &&
        arr[i + 6] &&
        arr[i + 7] &&
        arr[i + 8] &&
        !arr[i + 9] &&
        arr[i + 10]
      if (p1 || p2) hits += 40
    }
    return hits
  }
  for (let r = 0; r < n; r++) penalty += matchFinderLike(m[r])
  for (let c = 0; c < n; c++) {
    const col: boolean[] = []
    for (let r = 0; r < n; r++) col.push(m[r][c])
    penalty += matchFinderLike(col)
  }

  // Rule 4: Dark ratio balance
  let dark = 0
  for (let r = 0; r < n; r++) {
    for (let c = 0; c < n; c++) {
      if (m[r][c]) dark++
    }
  }
  const percent = (dark * 100) / (n * n)
  const k = Math.floor(Math.abs(percent - 50) / 5)
  penalty += k * 10

  return penalty
}

function drawFormatBits(m: boolean[][], formatBits: number): void {
  const n = m.length
  // Top-left around finder
  for (let i = 0; i <= 5; i++) m[8][i] = ((formatBits >>> (14 - i)) & 1) === 1
  m[8][7] = ((formatBits >>> 8) & 1) === 1
  m[8][8] = ((formatBits >>> 7) & 1) === 1
  m[7][8] = ((formatBits >>> 6) & 1) === 1
  for (let i = 9; i <= 14; i++) m[14 - i][8] = ((formatBits >>> (14 - i)) & 1) === 1

  // Bottom-left & top-right
  for (let i = 0; i < 8; i++) m[8][n - 1 - i] = ((formatBits >>> i) & 1) === 1
  for (let i = 0; i < 7; i++) m[n - 1 - i][8] = ((formatBits >>> (14 - i)) & 1) === 1
}

/**
 * Generates an ISO/IEC 18004 QR Code matrix and a crisp single-path SVG payload.
 */
export function generateQrCodeSvg(text: string, quietZone = 3): QrCodeSvgData {
  const payload = encodeUtf8Bytes(text)
  const spec = chooseVersionSpec(payload.length)
  const n = spec.version * 4 + 17

  const modules: boolean[][] = Array.from({ length: n }, () => Array<boolean>(n).fill(false))
  const isFunc: boolean[][] = Array.from({ length: n }, () => Array<boolean>(n).fill(false))

  const setFunc = (r: number, c: number, dark: boolean) => {
    if (r < 0 || r >= n || c < 0 || c >= n) return
    modules[r][c] = dark
    isFunc[r][c] = true
  }

  // 1. Finder patterns + separators
  const drawFinder = (top: number, left: number) => {
    for (let dr = -1; dr <= 7; dr++) {
      for (let dc = -1; dc <= 7; dc++) {
        const r = top + dr
        const c = left + dc
        if (r < 0 || r >= n || c < 0 || c >= n) continue
        const inOuter = dr >= 0 && dr <= 6 && dc >= 0 && dc <= 6
        const dark =
          inOuter &&
          (dr === 0 || dr === 6 || dc === 0 || dc === 6 || (dr >= 2 && dr <= 4 && dc >= 2 && dc <= 4))
        setFunc(r, c, dark)
      }
    }
  }
  drawFinder(0, 0)
  drawFinder(0, n - 7)
  drawFinder(n - 7, 0)

  // 2. Alignment patterns
  const centers = spec.alignCenters
  for (const rCenter of centers) {
    for (const cCenter of centers) {
      if (isFunc[rCenter][cCenter]) continue
      for (let dr = -2; dr <= 2; dr++) {
        for (let dc = -2; dc <= 2; dc++) {
          const dist = Math.max(Math.abs(dr), Math.abs(dc))
          setFunc(rCenter + dr, cCenter + dc, dist !== 1)
        }
      }
    }
  }

  // 3. Timing patterns
  for (let i = 8; i < n - 8; i++) {
    if (!isFunc[6][i]) setFunc(6, i, i % 2 === 0)
    if (!isFunc[i][6]) setFunc(i, 6, i % 2 === 0)
  }

  // 4. Reserve format areas + dark module
  for (let i = 0; i <= 8; i++) {
    if (!isFunc[8][i]) setFunc(8, i, false)
    if (!isFunc[i][8]) setFunc(i, 8, false)
  }
  for (let i = 0; i < 8; i++) {
    setFunc(8, n - 1 - i, false)
    if (i < 7) setFunc(n - 1 - i, 8, false)
  }
  setFunc(n - 8, 8, true)

  // 5. Version info for V7+
  if (spec.version >= 7) {
    const verBits = bchVersionBits(spec.version)
    for (let i = 0; i < 18; i++) {
      const bit = ((verBits >>> i) & 1) === 1
      const a = Math.floor(i / 3)
      const b = n - 11 + (i % 3)
      setFunc(a, b, bit)
      setFunc(b, a, bit)
    }
  }

  // 6. Place data + ECC bits in standard upward/downward zig-zag columns
  const dataCodewords = buildDataCodewords(payload, spec)
  const allBytes = interleaveBlocks(dataCodewords, spec)
  const totalBits = allBytes.length * 8
  let bitIdx = 0
  let upward = true

  for (let right = n - 1; right >= 1; right -= 2) {
    if (right === 6) right = 5
    for (let step = 0; step < n; step++) {
      const r = upward ? n - 1 - step : step
      for (let j = 0; j < 2; j++) {
        const c = right - j
        if (isFunc[r][c]) continue
        let bit = false
        if (bitIdx < totalBits) {
          bit = ((allBytes[bitIdx >>> 3] >>> (7 - (bitIdx & 7))) & 1) === 1
          bitIdx++
        }
        modules[r][c] = bit
      }
    }
    upward = !upward
  }

  // 7. Pick optimal mask (ECC Level M format indicator = 0b00)
  let bestMask = 0
  let bestPenalty = Number.POSITIVE_INFINITY
  let bestMatrix: boolean[][] = modules

  for (let mask = 0; mask < 8; mask++) {
    const candidate = modules.map((row, r) =>
      row.map((val, c) => (isFunc[r][c] ? val : applyMaskBit(mask, r, c) ? !val : val)),
    )
    drawFormatBits(candidate, bchFormatBits(0b00, mask))
    const p = evaluatePenalty(candidate)
    if (p < bestPenalty) {
      bestPenalty = p
      bestMask = mask
      bestMatrix = candidate
    }
  }
  void bestMask

  // 8. Build compact SVG path combining horizontal dark runs per row
  const pathParts: string[] = []
  for (let r = 0; r < n; r++) {
    let c = 0
    while (c < n) {
      if (!bestMatrix[r][c]) {
        c++
        continue
      }
      const start = c
      while (c < n && bestMatrix[r][c]) c++
      const len = c - start
      pathParts.push(`M${start + quietZone} ${r + quietZone}h${len}v1h-${len}z`)
    }
  }

  const totalSize = n + quietZone * 2
  return {
    version: spec.version,
    size: n,
    quietZone,
    viewBox: `0 0 ${totalSize} ${totalSize}`,
    pathData: pathParts.join(''),
    modules: bestMatrix,
  }
}
