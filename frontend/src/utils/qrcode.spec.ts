import { describe, expect, it } from 'vitest'
import { generateQrCodeSvg } from './qrcode'

describe('generateQrCodeSvg', () => {
  it('encodes LAN HTTP URLs into a valid ISO/IEC 18004 QR matrix with finder patterns and dark module', () => {
    const qr = generateQrCodeSvg('http://192.168.1.105:8765/')
    expect(qr.version).toBe(2) // 26 bytes fits V2-M (max 26 bytes)
    expect(qr.size).toBe(25)
    expect(qr.viewBox).toBe('0 0 31 31')
    expect(qr.pathData.length).toBeGreaterThan(50)

    // Verify top-left 7x7 finder pattern outer ring and 3x3 center
    expect(qr.modules[0][0]).toBe(true)
    expect(qr.modules[0][6]).toBe(true)
    expect(qr.modules[1][1]).toBe(false)
    expect(qr.modules[3][3]).toBe(true)
    // Mandatory dark module at (size - 8, 8)
    expect(qr.modules[qr.size - 8][8]).toBe(true)
  })

  it('scales cleanly across longer URLs up to Version 7+ (with version info)', () => {
    const longUrl = 'http://100.100.100.100:18765/?share=cs2backup-very-long-hostname-test-padding-1234567890-abcdef-ghijkl-mnopqr-stuvwx-yz0123456789'
    const qr = generateQrCodeSvg(longUrl)
    expect(qr.version).toBeGreaterThanOrEqual(7)
    expect(qr.size).toBe(qr.version * 4 + 17)
    expect(qr.modules.length).toBe(qr.size)
  })

  it('throws cleanly when exceeding supported capacity', () => {
    expect(() => generateQrCodeSvg('x'.repeat(250))).toThrow()
  })
})
