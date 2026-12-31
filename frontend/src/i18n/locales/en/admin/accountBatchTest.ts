export default {
  accountBatchTest: {
    title: 'Account Batch Test',
    description: 'Filter accounts, assign per-account models, and compare static HTML outputs side by side',
    readOnlyHint: 'Read-only probe · No account changes · Offline sandbox',
    testCase: 'Test Case',
    reasoningEffort: 'Reasoning Effort',
    reasoningEffortOptions: {
      max: 'Max (Highest)',
      xhigh: 'XHigh',
      high: 'High',
      medium: 'Medium',
      low: 'Low',
      default: 'Model Default'
    },
    concurrency: 'Concurrency',
    prompt: 'Test Prompt',
    promptPlaceholder: 'Enter the prompt sent to each selected account',
    editPrompt: 'View / Edit Prompt',
    hidePrompt: 'Hide Prompt',
    resetPrompt: 'Reset Default',
    tabs: {
      setup: 'Setup & Accounts',
      gallery: 'Gallery'
    },
    presets: {
      pelicanSvg: {
        name: 'Pelican Test (SVG 2D Animation HTML)',
        desc: 'Asks each model to generate a static HTML page with an SVG 2D animation of a pelican riding a bicycle'
      }
    },
    history: {
      currentRun: 'Current Run',
      emptyShort: 'No history yet (keeps last 5)',
      newRun: 'New Test',
      saving: 'Saving...',
      saved: 'Saved locally (last 5 kept)',
      saveFailed: 'Failed to save history',
      deleteConfirm: 'Delete this history run and its local HTML files?',
      deleted: 'History run deleted',
      loadingHtml: 'Loading local HTML...'
    },
    selection: {
      selectedCount: '{count} selected',
      totalMatched: '{total} total',
      clearSelection: 'Clear',
      batchModelPlaceholder: 'Pick or type model ID to fill',
      batchPlatformAll: 'All Selected Platforms',
      applyModelToSelected: 'Apply',
      loadingModels: 'Loading models...',
      modelInputPlaceholder: 'Leave empty for account default, or enter model ID',
      switchToCustomModel: 'Switch to manual model input',
      switchToModelSelect: 'Switch back to model dropdown',
      startTest: 'Start Batch Test ({count})',
      stopTest: 'Stop Test',
      noAccountsMatched: 'No accounts match the current filters',
      selectAtLeastOne: 'Please select at least one account',
      promptRequired: 'Please enter a test prompt'
    },
    gallery: {
      empty: 'No test results yet. Pick accounts to start a batch test.',
      goSetup: 'Select Accounts',
      noMatchedResults: 'No results match the current filter',
      filterAll: 'All',
      filterWithHtml: 'Rendered',
      filterNoHtml: 'No HTML',
      filterError: 'Failed',
      filterRunning: 'Running',
      searchPlaceholder: 'Search account or model...',
      allPlatforms: 'All Platforms',
      waiting: 'Queued...',
      waitingResponse: 'Waiting for response...',
      waitingResponseHint: 'Reasoning models may think for a while before outputting HTML',
      thinking: 'Thinking ({chars} chars)...',
      streaming: 'Generating ({chars} chars)...',
      cancelledHint: 'Test cancelled (page reload or manual stop)',
      retryFailed: 'Retry Failed ({count})',
      noHtmlHint: 'Model responded, but no renderable HTML / SVG was detected',
      htmlNotLoaded: 'Local HTML artifact not found',
      enlarge: 'Expand',
      viewCode: 'Source',
      downloadHtml: 'Download',
      retry: 'Retry',
      copyCode: 'Copy Code',
      copied: 'Copied to clipboard',
      prevCard: 'Previous',
      nextCard: 'Next',
      sourceTitle: 'HTML & Raw Output',
      tabHtml: 'Extracted HTML',
      tabRaw: 'Raw Model Output',
      status: {
        pending: 'Pending',
        running: 'Running',
        success: 'Rendered',
        no_html: 'No HTML',
        error: 'Failed',
        cancelled: 'Cancelled'
      }
    }
  }
}
