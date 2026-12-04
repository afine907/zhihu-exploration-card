import '@testing-library/jest-dom/vitest'

/**
 * jsdom 缺失的浏览器 API。
 * Motion 的 layout 动画依赖 ResizeObserver；useReducedMotion 依赖 matchMedia。
 * 单测里默认「未开启减弱动态」，具体用例可自行 stub 覆盖。
 */
if (!('matchMedia' in window)) {
  Object.defineProperty(window, 'matchMedia', {
    writable: true,
    value: (query: string) => ({
      matches: false,
      media: query,
      onchange: null,
      addListener: () => {},
      removeListener: () => {},
      addEventListener: () => {},
      removeEventListener: () => {},
      dispatchEvent: () => false,
    }),
  })
}

if (!('ResizeObserver' in globalThis)) {
  class ResizeObserverStub {
    observe() {}
    unobserve() {}
    disconnect() {}
  }
  Object.defineProperty(globalThis, 'ResizeObserver', {
    writable: true,
    value: ResizeObserverStub,
  })
}
