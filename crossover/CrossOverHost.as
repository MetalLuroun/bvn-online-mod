package {
    import flash.display.*;
    import flash.events.*;
    import flash.filesystem.*;
    import flash.system.*;
    import flash.text.*;
    import flash.utils.ByteArray;

    // Under Wine the virtual entry in the original Windows launcher can
    // report a bogus file size. Read that entry through AIR's stream API in
    // the same process. No game bytes are written out or bundled with the mod.
    [SWF(width="800",height="600",backgroundColor="#090909",frameRate="60")]
    public final class CrossOverHost extends Sprite {
        private var view:Loader=new Loader();
        public function CrossOverHost(){
            stage.scaleMode=StageScaleMode.SHOW_ALL;
            stage.align="";
            addChild(view);
            view.contentLoaderInfo.addEventListener(IOErrorEvent.IO_ERROR,failed);
            view.contentLoaderInfo.addEventListener(SecurityErrorEvent.SECURITY_ERROR,failed);
            var input:FileStream=new FileStream();
            try{
                var entry:File=File.applicationDirectory.resolvePath("launch.swf");
                input.open(entry,FileMode.READ);
                var bytes:ByteArray=new ByteArray();
                input.readBytes(bytes);
                bytes.position=0;
                var ctx:LoaderContext=new LoaderContext(false,ApplicationDomain.currentDomain);
                ctx.allowCodeImport=true;
                view.loadBytes(bytes,ctx);
            }catch(err:Error){failed(null)}
            finally{try{input.close()}catch(ignore:Error){}}
        }
        private function failed(e:Event):void{
            var msg:TextField=new TextField();
            msg.defaultTextFormat=new TextFormat("_sans",18,0xffdc8e);
            msg.x=44;msg.y=200;msg.width=715;msg.height=120;msg.wordWrap=true;
            msg.text="无法读取原版入口。请确认使用完整的 3.8.8.6 Windows 版，保留原版 EXE、Adobe AIR、assets 和 version.json，再从 BVN-Online 启动。";
            addChild(msg);
        }
    }
}
