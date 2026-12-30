import { describe, it, expect } from 'vitest'
import { searchCommands } from './cfgCommands'
import {
  boundedEditDistance,
  matchesFuzzyQuery,
  scoreChineseSubsequence,
  scoreEnglishSubsequence,
} from './commandFuzzySearch'

describe('commandFuzzySearch — CS2 全量模糊检索引擎', () => {
  describe('中文口语与同义词召回（含缺失核心动作与机翻修复）', () => {
    it('搜「前进 / 向前 / 往前」命中 +forward 且置顶', () => {
      for (const q of ['前进', '向前', '往前']) {
        const hits = searchCommands(q, 10).map((c) => c.name)
        expect(hits[0], q).toBe('+forward')
      }
    })

    it('搜基础移动与交互口语：后退/左移/右移/静步/蹲/跳/开火/开镜/换弹/拆包/丢枪', () => {
      expect(searchCommands('后退', 5)[0].name).toBe('+back')
      expect(searchCommands('左移', 5).map((c) => c.name)).toContain('+left')
      expect(searchCommands('右移', 5).map((c) => c.name)).toContain('+right')
      expect(searchCommands('静步', 10).map((c) => c.name)).toContain('+sprint')
      expect(searchCommands('静步', 10).map((c) => c.name)).toContain('option_speed_method')
      expect(searchCommands('蹲下', 5).map((c) => c.name)).toContain('+duck')
      expect(searchCommands('跳跃', 5)[0].name).toBe('+jump')
      expect(searchCommands('开枪', 5)[0].name).toBe('+attack')
      expect(searchCommands('换弹', 5)[0].name).toBe('+reload')
      expect(searchCommands('拆包', 5)[0].name).toBe('+use')
      expect(searchCommands('丢枪', 5)[0].name).toBe('drop')
    })

    it('修复空描述/机翻盲区：左右手/闭麦/残局/检视/手雷/切刀/火瓶', () => {
      expect(searchCommands('左右手', 5).map((c) => c.name)).toContain('switchhands')
      expect(searchCommands('换手', 5).map((c) => c.name)).toContain('switchhands')
      expect(searchCommands('闭麦', 10).map((c) => c.name)).toContain('clutch_mode_toggle')
      expect(searchCommands('闭麦', 10).map((c) => c.name)).toContain('voice_modenable')
      expect(searchCommands('残局', 5).map((c) => c.name)).toContain('clutch_mode_toggle')
      expect(searchCommands('检视', 5).map((c) => c.name)).toContain('+lookatweapon')
      expect(searchCommands('看枪', 5).map((c) => c.name)).toContain('+lookatweapon')
      expect(searchCommands('手雷', 5).map((c) => c.name)).toContain('slot6')
      expect(searchCommands('切刀', 5)[0].name).toBe('slot3')
      expect(searchCommands('火瓶', 5).map((c) => c.name)).toContain('slot10')
    })

    it('无空格中文复合词自动切分：雷达缩放 / 准星颜色 / 帧率上限 / 残局闭麦', () => {
      expect(searchCommands('雷达缩放', 5).map((c) => c.name)).toContain('cl_radar_scale')
      expect(searchCommands('准星颜色', 10).map((c) => c.name)).toContain('cl_crosshaircolor')
      expect(searchCommands('帧率上限', 5).map((c) => c.name)).toContain('fps_max')
      expect(searchCommands('残局闭麦', 5).map((c) => c.name)).toContain('clutch_mode_toggle')
    })
  })

  describe('排序倒挂修复（常用核心指令稳居前列）', () => {
    it('搜「灵敏度」第 1 位是 sensitivity', () => {
      const top5 = searchCommands('灵敏度', 5).map((c) => c.name)
      expect(top5[0]).toBe('sensitivity')
    })

    it('搜「雷达」前 3 位全是雷达相关指令而非 hidehud', () => {
      const top3 = searchCommands('雷达', 3).map((c) => c.name)
      expect(top3.every((n) => n.includes('radar'))).toBe(true)
      expect(top3).toContain('cl_radar_scale')
    })

    it('搜「帧率」前 5 位包含 fps_max 与 cl_showfps', () => {
      const top5 = searchCommands('帧率', 5).map((c) => c.name)
      expect(top5).toContain('fps_max')
      expect(top5).toContain('cl_showfps')
    })
  })

  describe('紧凑中文子序列与精简拼音', () => {
    it('紧凑中文子序列：「雷缩放」命中 cl_radar_scale', () => {
      expect(scoreChineseSubsequence('雷达缩放', '雷缩放')).toBeGreaterThan(0)
      expect(searchCommands('雷缩放', 10).map((c) => c.name)).toContain('cl_radar_scale')
    })

    it('精简拼音全拼与安全缩写：qianjin / jingbu / zhunxing / zuoyoushou / lmd', () => {
      expect(searchCommands('qianjin', 5)[0].name).toBe('+forward')
      expect(searchCommands('jingbu', 5).map((c) => c.name)).toContain('+sprint')
      expect(searchCommands('zhunxing', 10).some((c) => c.name.startsWith('cl_crosshair'))).toBe(true)
      expect(searchCommands('zuoyoushou', 5).map((c) => c.name)).toContain('switchhands')
      expect(searchCommands('lmd', 5)[0].name).toBe('sensitivity')
    })

    it('真实英文前缀不被拼音或 Pass 2 污染：cl_crosshair 仍 100% 为前缀命中', () => {
      const hits = searchCommands('cl_crosshair', 60).map((c) => c.name)
      expect(hits.length).toBeGreaterThan(5)
      expect(hits.every((n) => n.startsWith('cl_crosshair'))).toBe(true)
    })
  })

  describe('Pass 2：英文词首缩略词、边界有序子序列与拼写容错', () => {
    it('英文有序子序列：clrdsc 命中 cl_radar_scale，clsfps 命中 cl_showfps', () => {
      expect(scoreEnglishSubsequence('cl_radar_scale', 'clrdsc')).toBeGreaterThan(150)
      expect(searchCommands('clrdsc', 10).map((c) => c.name)).toContain('cl_radar_scale')
      expect(searchCommands('clsfps', 10).map((c) => c.name)).toContain('cl_showfps')
    })

    it('词首缩略词：crs 命中 cl_radar_scale', () => {
      expect(searchCommands('crs', 15).map((c) => c.name)).toContain('cl_radar_scale')
    })

    it('有界 Damerau-Levenshtein 拼写容错：缺字 / 错字 / 换位', () => {
      expect(boundedEditDistance('noclpi', 'noclip', 1)).toBe(1)
      expect(boundedEditDistance('senstivity', 'sensitivity', 2)).toBe(1)
      expect(searchCommands('senstivity', 5)[0].name).toBe('sensitivity')
      expect(searchCommands('noclpi', 5)[0].name).toBe('noclip')
      expect(searchCommands('cl_crosshar', 10).some((c) => c.name.startsWith('cl_crosshair'))).toBe(true)
      expect(searchCommands('crosshar', 10).some((c) => c.name.includes('crosshair'))).toBe(true)
    })

    it('无意义长乱码依然返回空，不胡乱兜底', () => {
      expect(searchCommands('zzzzzz')).toEqual([])
      expect(searchCommands('qqqxxxvvv')).toEqual([])
    })
  })

  describe('matchesFuzzyQuery — UI 列表通用模糊过滤', () => {
    it('按口语反查已绑定的按键与参数行', () => {
      expect(matchesFuzzyQuery('前进', ['+forward', '向前移动', 'w', 'W'], ['+forward'])).toBe(true)
      expect(matchesFuzzyQuery('切刀', ['slot3', '切出匕首', '3'], ['slot3'])).toBe(true)
      expect(matchesFuzzyQuery('闭麦', ['clutch_mode_toggle', '残局静音开关', 'v'], ['clutch_mode_toggle'])).toBe(true)
      expect(matchesFuzzyQuery('clrdsc', ['toggle cl_radar_scale 0.4 0.85', '切换雷达缩放'], ['toggle cl_radar_scale 0.4 0.85'])).toBe(true)
      expect(matchesFuzzyQuery('senstivity', ['sensitivity', '设置鼠标灵敏度', '1.2'], ['sensitivity'])).toBe(true)
      expect(matchesFuzzyQuery('zzzzzz', ['sensitivity', '设置鼠标灵敏度', '1.2'], ['sensitivity'])).toBe(false)
    })
  })
})
