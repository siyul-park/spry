; O0
func __main__.<module>
@b0:
; loop.py:0
0000:	global.get 0x0000
0003:	local.set 0x00
0005:	local.get 0x00
0007:	i32.eqz
0008:	br_if L0014
@b1:
0011:	br L0067
@b2:
L0014:
0014:	i32.const 0x00000000
0019:	i32.eqz
0020:	global.set 0x0000
0023:	const.get 0x0000
0026:	global.set 0x0001
0029:	const.get 0x0001
0032:	global.set 0x0002
; loop.py:10
0035:	i64.const 0x000000000000000A
0044:	const.get 0x0002
0047:	call
0048:	local.set 0x01
0050:	local.get 0x01
0052:	const.get 0x0003
0055:	call
0056:	const.get 0x0004
0059:	string.concat
0060:	const.get 0x0005
0063:	call
0064:	br L0067
L0067:
0067:	nop

func __main__.total
.local 0 n
.local 1 i
.local 2 s
.local 3 s
.local 1 i
@b0:
; loop.py:4
0000:	i64.const 0x0000000000000000
0009:	i64.const 0x0000000000000000
0018:	local.set 0x02
0020:	local.set 0x01
@b1:
L0022:
0022:	local.get 0x01
0024:	ref.test 0x0000
0027:	local.get 0x00
0029:	ref.test 0x0000
0032:	i32.and
0033:	i32.eqz
0034:	br_if L0122
0037:	local.get 0x01
0039:	ref.cast 0x0000
0042:	local.get 0x00
0044:	ref.cast 0x0000
0047:	i64.lt_s
L0048:
0048:	i32.eqz
0049:	br_if L0119
@b2:
; loop.py:5
0052:	local.get 0x02
0054:	ref.test 0x0000
0057:	local.get 0x01
0059:	ref.test 0x0000
0062:	i32.and
0063:	i32.eqz
0064:	br_if L0134
0067:	local.get 0x02
0069:	ref.cast 0x0000
0072:	local.get 0x01
0074:	ref.cast 0x0000
0077:	i64.add_ovf_s
0078:	br_if L0133
L0081:
0081:	local.set 0x03
; loop.py:6
0083:	local.get 0x01
0085:	ref.test 0x0000
0088:	i32.eqz
0089:	br_if L0146
0092:	local.get 0x01
0094:	ref.cast 0x0000
0097:	i64.const 0x0000000000000001
0106:	i64.add_ovf_s
0107:	br_if L0145
L0110:
0110:	local.set 0x01
0112:	local.get 0x03
0114:	local.set 0x02
0116:	br L0022
@b3:
@b4:
L0119:
; loop.py:7
0119:	local.get 0x02
0121:	return
L0122:
; loop.py:4
0122:	local.get 0x01
0124:	local.get 0x00
0126:	const.get 0x0006
0129:	call
0130:	br L0048
L0133:
; loop.py:5
0133:	drop
L0134:
0134:	local.get 0x02
0136:	local.get 0x01
0138:	const.get 0x0007
0141:	call
0142:	br L0081
L0145:
; loop.py:6
0145:	drop
L0146:
0146:	local.get 0x01
0148:	i64.const 0x0000000000000001
0157:	const.get 0x0007
0160:	call
0161:	br L0110
; O2
func __main__.<module>
; loop.py:0
0000:	global.get 0x0000
0003:	local.tee 0x00
0005:	const.get 0x0008
0008:	i32.ne
0009:	br_if L0060
0012:	const.get 0x0009
0015:	global.set 0x0000
0018:	const.get 0x0000
0021:	global.set 0x0001
0024:	const.get 0x0001
0027:	global.set 0x0002
; loop.py:10
0030:	i64.const 0x000000000000000A
0039:	const.get 0x0002
0042:	call
0043:	local.tee 0x01
0045:	const.get 0x0003
0048:	call
0049:	const.get 0x0004
0052:	string.concat
0053:	const.get 0x0005
0056:	call
0057:	br L0060
L0060:

func __main__.total
; loop.py:0
0000:	local.get 0x00
0002:	ref.test 0x0000
0005:	i32.eqz
0006:	br_if L0156
0009:	local.get 0x00
0011:	ref.cast 0x0000
0014:	local.set 0x05
0016:	i64.const 0x4000000000000000
0025:	local.get 0x05
0027:	local.get 0x05
0029:	i64.const 0x4000000000000000
0038:	i64.gt_s
0039:	select
0040:	local.set 0x05
0042:	i64.const 0xC000000000000000
0051:	local.get 0x05
0053:	local.get 0x05
0055:	i64.const 0xC000000000000000
0064:	i64.lt_s
0065:	select
0066:	local.set 0x05
0068:	local.get 0x05
L0070:
0070:	local.set 0x01
; loop.py:4
0072:	i64.const 0x0000000000000000
0081:	i64.const 0x0000000000000000
0090:	local.set 0x03
0092:	local.set 0x02
L0094:
0094:	local.get 0x02
0096:	local.get 0x01
0098:	i64.lt_s
0099:	i32.eqz
0100:	br_if L0153
; loop.py:0
0103:	local.get 0x02
0105:	local.set 0x04
; loop.py:5
0107:	local.get 0x03
0109:	ref.test 0x0000
0112:	i32.eqz
0113:	br_if L0169
0116:	local.get 0x03
0118:	ref.cast 0x0000
0121:	local.get 0x04
0123:	ref.cast 0x0000
0126:	i64.add_ovf_s
0127:	br_if L0168
L0130:
0130:	local.set 0x04
; loop.py:6
0132:	local.get 0x02
0134:	i64.const 0x0000000000000001
0143:	i64.add
0144:	local.get 0x04
0146:	local.set 0x03
0148:	local.set 0x02
0150:	br L0094
L0153:
; loop.py:7
0153:	local.get 0x03
0155:	return
L0156:
; loop.py:0
0156:	local.get 0x00
0158:	const.get 0x0006
0161:	call
0162:	ref.cast 0x0000
0165:	br L0070
L0168:
; loop.py:5
0168:	drop
L0169:
0169:	local.get 0x03
0171:	local.get 0x04
0173:	const.get 0x0007
0176:	call
0177:	br L0130
