/**
 * 直接移植 Google Stitch 交互稿的 tailwind.config（13 个 HTML 文件内联配置完全一致）。
 * 这样做的理由：令牌是设计稿的唯一事实来源，手工翻译会引入色值漂移。
 * 源：各 code.html 的 <script id="tailwind-config">
 *
 * @type {import('tailwindcss').Config}
 */
export default {
  darkMode: 'class', // 设计系统明确 Light mode only，此项仅为与稿一致
  content: ['./index.html', './src/**/*.{ts,tsx}'],
  theme: {
    extend: {
      colors: {
        'zhihu-blue': '#0084FF',
        'zhihu-blue-tint': '#ECF4FF',
        primary: '#0075E4',
        'primary-text': '#006CD1',
        'on-primary': '#FFFFFF',
        surface: '#F7F8FA',
        'on-surface': '#1A1A1A',
        'surface-card': '#FFFFFF',
        'on-surface-card': '#1A1A1A',
        'on-surface-variant': '#646464',
        outline: '#E8EBF0',
        'outline-strong': '#D5DAE2',
        'grade-verified': '#1F7A5A',
        'grade-consensus': '#2F6BFF',
        'grade-contested': '#C77A00',
        'grade-speculative': '#7A5AF8',
        'grade-legend': '#8A8F99',
        'grade-fiction': '#D94F8A',
      },
      borderRadius: {
        md: '12px',
        lg: '16px',
        xl: '24px',
        full: '9999px',
      },
      spacing: {
        'space-4': '4px',
        'space-8': '8px',
        'space-12': '12px',
        'space-16': '16px',
        'space-24': '24px',
        'space-32': '32px',
      },
      fontFamily: {
        headline: ['"Noto Sans SC"', '"PingFang SC"', 'sans-serif'],
        title: ['"Noto Sans SC"', '"PingFang SC"', 'sans-serif'],
        body: ['"Noto Sans SC"', '"PingFang SC"', 'sans-serif'],
        label: ['"Noto Sans SC"', '"PingFang SC"', 'sans-serif'],
        caption: ['"Noto Sans SC"', '"PingFang SC"', 'sans-serif'],
      },
      fontSize: {
        'headline-lg': ['24px', { lineHeight: '32px', letterSpacing: '-0.2px', fontWeight: '600' }],
        'headline-md': ['20px', { lineHeight: '24px', letterSpacing: '-0.1px', fontWeight: '600' }],
        'title-sm': ['16px', { lineHeight: '22px', fontWeight: '600' }],
        'body-md': ['15px', { lineHeight: '22px', fontWeight: '400' }],
        'body-sm': ['14px', { lineHeight: '20px', fontWeight: '400' }],
        'label-md': ['14px', { lineHeight: '20px', fontWeight: '500' }],
        caption: ['12px', { lineHeight: '16px', fontWeight: '500' }],
      },
      transitionDuration: {
        'state-change': '150ms',
        'card-flip': '650ms',
        'card-expand': '420ms',
      },
      transitionDelay: {
        'state-change': '0ms',
        'card-flip': '0ms',
        'card-expand': '0ms',
      },
      transitionTimingFunction: {
        'state-change': 'ease-out',
        'card-flip': 'cubic-bezier(0.22, 1, 0.36, 1)',
        'card-expand': 'cubic-bezier(0.2, 0, 0, 1)',
      },
    },
  },
  plugins: [],
}
