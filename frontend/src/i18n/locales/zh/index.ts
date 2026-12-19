import feedback from './feedback'
import adminAccessKeys from './adminAccessKeys'
import mcp from './mcp'
import landing from './landing'
import common from './common'
import dashboard from './dashboard'
import channelMonitorV2 from './channelMonitorV2'
import batchImage from './batchImage'
import admin from './admin'
import misc from './misc'
import operations from './operations'
import operationsConsole from './operationsConsole'
import publicTransit from './publicTransit'
import pelican from './pelican'
import iqTest from './iqTest'

export default {
  ...feedback,
  operations,
  operationsConsole,
  adminAccessKeys,
  mcp,
  ...landing,
  ...common,
  ...dashboard,
  ...channelMonitorV2,
  ...batchImage,
  admin,
  ...misc,
  ...publicTransit,
  ...pelican,
  ...iqTest,
}
