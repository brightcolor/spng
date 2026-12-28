// Runs before every test file.
import { configure } from '@testing-library/preact'
import { WAIT_FOR_PAGE_MS } from '../test-limits'

configure({ asyncUtilTimeout: WAIT_FOR_PAGE_MS })
